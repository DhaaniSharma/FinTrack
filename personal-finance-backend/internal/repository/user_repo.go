package repository

import (
	"context"
	"errors"
	"fmt"

	"personal-finance-backend/pkg/crypto"
	"personal-finance-backend/pkg/database"

	"personal-finance-backend/internal/models"
)

/* Get User by Email or Username

Used during LOGIN

Flow:
1. User enters email or username
2. Backend searches DB
3. If found -> return user
4. If not found -> return error
*/

func GetUserByEmailOrUsername(identifier string) (*models.User, error) {
	query := `Select user_id, user_name, email, COALESCE(phone, ''), COALESCE(address, ''), COALESCE(password_hashed, ''), COALESCE(currency, 'USD'), google_id, auth_provider, COALESCE(age, 0), key_id from users where email=$1 or user_name=$1 LIMIT 1`
	row := database.DB.QueryRow(context.Background(), query, identifier)

	var user models.User
	err := row.Scan(
		&user.UserID,
		&user.UserName,
		&user.Email,
		&user.Phone,
		&user.Address,
		&user.PasswordHashed,
		&user.Currency,
		&user.GoogleID,
		&user.AuthProvider,
		&user.Age,
		&user.KeyID,
	)
	if err != nil {
		fmt.Printf("Login scan error: %v\n", err)
		return nil, errors.New("user not found")
	}

	// Get use the KeyID and get the relevant Wrapped_DEK
	var key_details models.KeyDetails

	query = `Select key_id, encrypted_DEK, kek_version from user_keys where key_id = $1 LIMIT 1`
	row = database.DB.QueryRow(context.Background(), query, user.KeyID)

	err = row.Scan(
		&key_details.KeyID,
		&key_details.EncryptedUserDataEncryptionKey,
		&key_details.KekVersion,
	)
	if err != nil {
		return nil, fmt.Errorf("Key not found : %w", err)
	}

	// Decrypt sensitive fields
	if user.Phone != "" {
		if dec, err := crypto.DecryptWithEnvelope(user.Phone, key_details.EncryptedUserDataEncryptionKey, user.UserID); err == nil {
			user.Phone = dec
		}
	}
	if user.Address != "" {
		if dec, err := crypto.DecryptWithEnvelope(user.Address, key_details.EncryptedUserDataEncryptionKey, user.UserID); err == nil {
			user.Address = dec
		}
	}

	return &user, nil
}

/* Create User

Used during SIGNUP

Steps :
1. Hash password (handeled in service layer)
2. Insert user into DB
3. Return created user ID
*/

func CreateUser(user *models.User) (int, error) {
	// 1. Insert user details first to generate user_id
	query := `Insert into users (user_name, email, password_hashed, currency, auth_provider) values ($1,$2,$3,$4,'local') returning user_id`

	var userID int
	err := database.DB.QueryRow(context.Background(), query, user.UserName, user.Email, user.PasswordHashed, user.Currency).Scan(&userID)
	if err != nil {
		return 0, err
	}

	encryptedUserDataEncryptionKey, err := crypto.CraeteUserDataEncryptionKey(userID)
	if err != nil {
		return 0, fmt.Errorf("Creation of Encrypted DEK failed : %w", err)
	}

	// 2. Encrypt and update phone/address if present
	if user.Phone != "" || user.Address != "" {
		var encryptedPhone, encryptedAddress string
		var cryptErr error

		if user.Phone != "" {
			encryptedPhone, cryptErr = crypto.EncryptWithEnvelope(userID, user.Phone, encryptedUserDataEncryptionKey)
			if cryptErr != nil {
				return userID, cryptErr
			}
		}
		if user.Address != "" {
			encryptedAddress, cryptErr = crypto.EncryptWithEnvelope(userID, user.Address, encryptedUserDataEncryptionKey)
			if cryptErr != nil {
				return userID, cryptErr
			}
		}

		updateQuery := `UPDATE users SET phone = $1, address = $2 WHERE user_id = $3`
		_, err = database.DB.Exec(context.Background(), updateQuery, encryptedPhone, encryptedAddress, userID)
		if err != nil {
			return userID, err
		}
	}

	// 3. Add the row in the user_keys, table in the database :
	var keyDetails models.KeyDetails
	keyDetails.EncryptedUserDataEncryptionKey = encryptedUserDataEncryptionKey
	keyDetails.KekVersion = 1

	query = `Insert into user_keys (user_id,encrypted_DEK,key_version) values ($1,$2,$3) returning key_id`
	err = database.DB.QueryRow(context.Background(), query, userID, keyDetails.EncryptedUserDataEncryptionKey, keyDetails.KekVersion).Scan(&keyDetails.KeyID)
	if err != nil {
		return 0, fmt.Errorf("Database insertion error : %w", err)
	}

	return userID, nil
}

/* Create Google User

Used when a user logs in with Google for the first time.
*/

func CreateGoogleUser(user *models.User) (int, error) {
	query := `Insert into users (user_name, email, google_id, auth_provider) values ($1,$2,$3,'google') returning user_id`

	var userID int

	err := database.DB.QueryRow(context.Background(), query, user.UserName, user.Email, user.GoogleID).Scan(&userID)
	if err != nil {
		return 0, err
	}

	var keyDetails models.KeyDetails

	encryptedUserDataEncryptionKey, err := crypto.CraeteUserDataEncryptionKey(userID)
	if err != nil {
		return 0, fmt.Errorf("Creation of Encrypted DEK failed : %w", err)
	}

	// Encrypt the email and add it into the database
	if user.Email != "" {
		encryptedEmail, cryptoErr := crypto.EncryptWithEnvelope(userID, user.Email, encryptedUserDataEncryptionKey)
		if cryptoErr != nil {
			return userID, cryptoErr
		}
		updateQuery := `UPDATE users SET email = $1 WHERE user_id = $2`
		_, err = database.DB.Exec(context.Background(), updateQuery, encryptedEmail, userID)
		if err != nil {
			return userID, err
		}
	}

	// Insert the details into the user_keys database :
	keyDetails.EncryptedUserDataEncryptionKey = encryptedUserDataEncryptionKey
	keyDetails.KekVersion = 1

	query = `Insert into user_keys (user_id,encrypted_DEK,key_version) values ($1,$2,$3) returning key_id`
	err = database.DB.QueryRow(context.Background(), query, userID, keyDetails.EncryptedUserDataEncryptionKey, keyDetails.KekVersion).Scan(&keyDetails.KeyID)
	if err != nil {
		return 0, fmt.Errorf("Database insertion error : %w", err)
	}

	return userID, nil
}

// Create a function GetUserByID :
func GetUserByID(userID int) (*models.User, error) {

	query := `
	 Select user_id, user_name, email, COALESCE(phone, ''), COALESCE(address, ''), COALESCE(password_hashed, ''), COALESCE(currency, 'USD'), google_id, auth_provider, COALESCE(age, 0), created_at, key_id
	 from users where user_id=$1
	`

	row := database.DB.QueryRow(context.Background(), query, userID)

	var user models.User

	err := row.Scan(
		&user.UserID,
		&user.UserName,
		&user.Email,
		&user.Phone,
		&user.Address,
		&user.PasswordHashed,
		&user.Currency,
		&user.GoogleID,
		&user.AuthProvider,
		&user.Age,
		&user.CreatedAt,
		&user.KeyID,
	)

	if err != nil {
		return nil, err
	}

	var keyDetails models.KeyDetails

	query = `Select encrypted_DEK from user_keys where key_id = $1 `
	row = database.DB.QueryRow(context.Background(), query, user.KeyID)

	err = row.Scan(
		&keyDetails.EncryptedUserDataEncryptionKey,
	)

	if err != nil {
		return nil, fmt.Errorf("Couldn't find the key_id : %w", err)
	}

	// Decrypt sensitive fields
	if user.Phone != "" {
		if dec, err := crypto.DecryptWithEnvelope(user.Phone, keyDetails.EncryptedUserDataEncryptionKey, userID); err == nil {
			user.Phone = dec
		}
	}
	if user.Address != "" {
		if dec, err := crypto.DecryptWithEnvelope(user.Address, keyDetails.EncryptedUserDataEncryptionKey, userID); err == nil {
			user.Address = dec
		}
	}

	return &user, nil
}

// UpdateUserAge sets a user's age during onboarding/profile update
func UpdateUserAge(userID int, age int) error {
	query := `UPDATE users SET age=$1 WHERE user_id=$2`
	_, err := database.DB.Exec(context.Background(), query, age, userID)
	return err
}
