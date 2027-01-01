package repository

import (
	"context"
	"fmt"
	"personal-finance-backend/internal/models"
	"personal-finance-backend/pkg/crypto"
	"personal-finance-backend/pkg/database"
	"strings"
)

func CreateExpense(expense models.Expense) error {
	query := `Select key_id from users where user_id = $1`
	row := database.DB.QueryRow(context.Background(), query, expense.UserID)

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
	encryptedDesc, err := crypto.EncryptWithEnvelope(expense.UserID, expense.Description, keyDetails.EncryptedUserDataEncryptionKey)
	if err != nil {
		return err
	}
	query = `INSERT INTO expenses (user_id, category, description, amount, expense_date) VALUES ($1, $2, $3, $4, $5)`
	_, err = database.DB.Exec(context.Background(), query, expense.UserID, expense.Category, encryptedDesc, expense.Amount, expense.ExpenseDate)
	return err
}

func CreateExpensesBatch(expenses []models.Expense) error {
	if len(expenses) == 0 {
		return nil
	}
	if len(expenses) == 1 {
		return CreateExpense(expenses[0])
	}

	userId := expenses[0].UserID

	query := `Select key_id from users where user_id = $1`
	row := database.DB.QueryRow(context.Background(), query, userId)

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

	valueStrings := make([]string, 0, len(expenses))
	valueArgs := make([]any, 0, len(expenses)*5)

	for i, exp := range expenses {
		encryptedDesc, err := crypto.EncryptWithEnvelope(exp.UserID, exp.Description, keyDetails.EncryptedUserDataEncryptionKey)
		if err != nil {
			return err
		}

		offset := i * 5
		valueStrings = append(valueStrings, fmt.Sprintf("($%d, $%d, $%d, $%d, $%d)", offset+1, offset+2, offset+3, offset+4, offset+5))
		valueArgs = append(valueArgs, exp.UserID, exp.Category, encryptedDesc, exp.Amount, exp.ExpenseDate)
	}

	query = fmt.Sprintf("INSERT INTO expenses (user_id, category, description, amount, expense_date) VALUES %s", strings.Join(valueStrings, ","))
	_, err = database.DB.Exec(context.Background(), query, valueArgs...)
	return err
}
