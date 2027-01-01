package repository

import (
	"context"
	"fmt"
	"personal-finance-backend/internal/models"
	"personal-finance-backend/pkg/crypto"
	"personal-finance-backend/pkg/database"
	"strings"
)

func CreateIncome(income models.Income) error {
	query := `Select key_id from users where user_id = $1`
	row := database.DB.QueryRow(context.Background(), query, income.UserID)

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
	encryptedSource, err := crypto.EncryptWithEnvelope(income.UserID, income.Source, keyDetails.EncryptedUserDataEncryptionKey)
	if err != nil {
		return err
	}
	query = `INSERT INTO incomes (user_id, source, amount, income_date) VALUES ($1, $2, $3, $4)`
	_, err = database.DB.Exec(context.Background(), query, income.UserID, encryptedSource, income.Amount, income.IncomeDate)
	return err
}

func CreateIncomesBatch(incomes []models.Income) error {
	if len(incomes) == 0 {
		return nil
	}
	if len(incomes) == 1 {
		return CreateIncome(incomes[0])
	}

	userID := incomes[0].UserID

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

	valueStrings := make([]string, 0, len(incomes))
	valueArgs := make([]interface{}, 0, len(incomes)*4)

	for i, inc := range incomes {
		encryptedSource, err := crypto.EncryptWithEnvelope(inc.UserID, inc.Source, keyDetails.EncryptedUserDataEncryptionKey)
		if err != nil {
			return err
		}

		offset := i * 4
		valueStrings = append(valueStrings, fmt.Sprintf("($%d, $%d, $%d, $%d)", offset+1, offset+2, offset+3, offset+4))
		valueArgs = append(valueArgs, inc.UserID, encryptedSource, inc.Amount, inc.IncomeDate)
	}

	query = fmt.Sprintf("INSERT INTO incomes (user_id, source, amount, income_date) VALUES %s", strings.Join(valueStrings, ","))
	_, err = database.DB.Exec(context.Background(), query, valueArgs...)
	return err
}
