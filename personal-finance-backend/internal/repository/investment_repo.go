package repository

import (
	"context"
	"fmt"
	"personal-finance-backend/internal/models"
	"personal-finance-backend/pkg/crypto"
	"personal-finance-backend/pkg/database"
	"strings"
)

func CreateInvestment(investment models.Investment) error {
	query := `Select key_id from users where user_id = $1`
	row := database.DB.QueryRow(context.Background(), query, investment.UserID)

	var keyDetails models.KeyDetails
	err := row.Scan(
		&keyDetails.KeyID,
	)
	if err != nil {
		return fmt.Errorf("Couldn't fetch the key_id : %w", err)
	}

	query = `Select encrypted_DEK from user_keys where key_id = $1`
	row = database.DB.QueryRow(context.Background(), query, keyDetails.KeyID)
	err = row.Scan(
		&keyDetails.EncryptedUserDataEncryptionKey,
	)
	if err != nil {
		return fmt.Errorf("Couldn't fetch the Encrypted DEK : %w: ", err)
	}

	// Store the encrypted Asset into the database :

	encryptedAsset, err := crypto.EncryptWithEnvelope(investment.UserID, investment.AssetType, keyDetails.EncryptedUserDataEncryptionKey)
	if err != nil {
		return err
	}
	query = `INSERT INTO investments (user_id, asset_type, amount, investment_date) VALUES ($1, $2, $3, $4)`
	_, err = database.DB.Exec(context.Background(), query, investment.UserID, encryptedAsset, investment.Amount, investment.InvestmentDate)
	return err
}

func CreateInvestmentsBatch(investments []models.Investment) error {

	userID := investments[0].UserID
	query := `Select key_id from users where user_id = $1`
	row := database.DB.QueryRow(context.Background(), query, userID)

	var keyDetails models.KeyDetails
	err := row.Scan(
		&keyDetails.KeyID,
	)
	if err != nil {
		return fmt.Errorf("Couldn't fetch the key_id : %w", err)
	}

	query = `Select encrypted_DEK from user_keys where key_id = $1`
	row = database.DB.QueryRow(context.Background(), query, keyDetails.KeyID)
	err = row.Scan(
		&keyDetails.EncryptedUserDataEncryptionKey,
	)
	if err != nil {
		return fmt.Errorf("Couldn't fetch the Encrypted DEK : %w: ", err)
	}
	if len(investments) == 0 {
		return nil
	}
	if len(investments) == 1 {
		return CreateInvestment(investments[0])
	}

	valueStrings := make([]string, 0, len(investments))
	valueArgs := make([]interface{}, 0, len(investments)*4)

	for i, inv := range investments {
		encryptedAsset, err := crypto.EncryptWithEnvelope(inv.UserID, inv.AssetType, keyDetails.EncryptedUserDataEncryptionKey)
		if err != nil {
			return err
		}

		offset := i * 4
		valueStrings = append(valueStrings, fmt.Sprintf("($%d, $%d, $%d, $%d)", offset+1, offset+2, offset+3, offset+4))
		valueArgs = append(valueArgs, inv.UserID, encryptedAsset, inv.Amount, inv.InvestmentDate)
	}

	query := fmt.Sprintf("INSERT INTO investments (user_id, asset_type, amount, investment_date) VALUES %s", strings.Join(valueStrings, ","))
	_, err := database.DB.Exec(context.Background(), query, valueArgs...)
	return err
}

func GetInvestments(userID int) ([]models.Investment, error) {
	query := `SELECT id, user_id, asset_type, amount, COALESCE(investment_date::TEXT, '') FROM investments WHERE user_id=$1 ORDER BY investment_date DESC`
	rows, err := database.DB.Query(context.Background(), query, userID)
	if err != nil {
		return []models.Investment{}, err
	}
	defer rows.Close()

	query = `Select key_id from users where user_id = $1`
	row := database.DB.QueryRow(context.Background(), query, userID)

	var keyDetails models.KeyDetails
	err = row.Scan(
		&keyDetails.KeyID,
	)
	if err != nil {
		return nil, fmt.Errorf("Couldn't fetch the key_id : %w", err)
	}

	query = `Select encrypted_DEK from user_keys where key_id = $1`
	row = database.DB.QueryRow(context.Background(), query, keyDetails.KeyID)
	err = row.Scan(
		&keyDetails.EncryptedUserDataEncryptionKey,
	)
	if err != nil {
		return nil, fmt.Errorf("Couldn't fetch the Encrypted DEK : %w: ", err)
	}

	var invs []models.Investment
	for rows.Next() {
		var i models.Investment
		if err := rows.Scan(&i.ID, &i.UserID, &i.AssetType, &i.Amount, &i.InvestmentDate); err == nil {
			if dec, errDec := crypto.DecryptWithEnvelope(i.AssetType, keyDetails.EncryptedUserDataEncryptionKey, userID); errDec == nil {
				i.AssetType = dec
			}
			invs = append(invs, i)
		}
	}
	return invs, nil
}
