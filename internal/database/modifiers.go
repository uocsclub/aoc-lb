package database

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"uocsclub.net/aoclb/internal/types"
)

func (d *DatabaseInst) GetUserSubmissions(year int, aocUserId int) ([]*types.AOCUserSubmission, error) {
	d.dbLock.Lock()
	defer d.dbLock.Unlock()

	return getUserSubmissionsByFilter(d.db, "user_id = ? AND year = ?", &d.yearConfig, aocUserId, year)
}

func (d *DatabaseInst) CanSubmitModifier(year int) bool {
	var config YearConfig
	var exists bool
	if config, exists = d.yearConfig[year]; !exists {
		return false
	}

	now := time.Now()

	if now.Before(config.SubmissionStart) || now.After(config.SubmissionEnd) {
		return false
	}

	return true
}

func (d *DatabaseInst) AddUserSubmission(year int, submission *types.AOCUserSubmission) (*types.AOCUserSubmission, error) {
	if !d.CanSubmitModifier(year) {
		return nil, errors.New("Leaderboard frozen")
	}
	d.dbLock.Lock()
	defer d.dbLock.Unlock()

	db, err := d.db.Begin()
	if err != nil {
		return nil, err
	}

	row := db.QueryRow(`
		INSERT INTO modifier_submission (
		year,
		user_id,
		day,
		submission_url,
		language_name) 
		VALUES (?, ?, ?, ?, ?) RETURNING id;
		`,
		year,
		submission.AocUserId,
		fmt.Sprintf("%02dd%d", submission.Date, submission.Star),
		submission.SubmissionUrl,
		submission.LanguageName,
	)

	var id int
	if scanErr := row.Scan(&id); scanErr != nil {
		db.Rollback()
		log.Println(scanErr)
		return nil, scanErr
	}

	db.Commit()

	submission.Id = id
	return submission, nil
}

func (d *DatabaseInst) UpdateUserSubmission(submission *types.AOCUserSubmission) (*types.AOCUserSubmission, error) {
	if !d.CanSubmitModifier(submission.Year) {
		return nil, errors.New("Leaderboard frozen")
	}
	d.dbLock.Lock()
	defer d.dbLock.Unlock()

	db, err := d.db.Begin()
	if err != nil {
		return nil, err
	}

	_, err = db.Exec(`
		UPDATE modifier_submission SET
		day = ?,
		submission_url = ?,
		language_name = ?
		WHERE id = ?;
		`,
		fmt.Sprintf("%02dd%d", submission.Date, submission.Star),
		submission.SubmissionUrl,
		submission.LanguageName,
		submission.Id,
	)

	if err != nil {
		db.Rollback()
		log.Println(err)
		return nil, err
	}

	db.Commit()

	return submission, nil
}

func (d *DatabaseInst) DeleteUserSubmission(submissionId int) error {
	// do this before lock to avoid deadlock
	sub, err := d.GetUserSubmissionById(submissionId)
	if err != nil {
		return err
	}
	if sub == nil {
		return errors.New("Not found")
	}
	if !d.CanSubmitModifier(sub.Year) {
		return errors.New("Leaderboard frozen")
	}
	d.dbLock.Lock()
	defer d.dbLock.Unlock()

	db, err := d.db.Begin()
	if err != nil {
		return err
	}

	_, err = db.Exec(`
		DELETE FROM modifier_submission WHERE id = ?; `,
		submissionId,
	)

	if err != nil {
		db.Rollback()
		log.Println(err)
		return err
	}

	db.Commit()

	return nil
}

func (d *DatabaseInst) GetUserSubmissionById(submissionId int) (*types.AOCUserSubmission, error) {
	d.dbLock.Lock()
	defer d.dbLock.Unlock()

	submissions, err := getUserSubmissionsByFilter(d.db, " id = ?", &d.yearConfig, submissionId)
	if err != nil {
		return nil, err
	}
	if len(submissions) == 0 {
		return nil, nil
	}

	return submissions[0], nil
}

func (d *DatabaseInst) GetModifiers(year int) []*types.AOCSubmissionModifier {
	out := []*types.AOCSubmissionModifier{}

	if _, exists := d.yearConfig[year]; !exists {
		return out
	}

	for k, v := range d.yearConfig[year].Modifiers {
		out = append(out, &types.AOCSubmissionModifier{
			LanguageName:       k,
			ModifierDecPercent: v,
		})
	}

	return out
}

func (d *DatabaseInst) GetModifiersByLanguageName(year int, languageName string) *types.AOCSubmissionModifier {
	if _, exists := d.yearConfig[year]; !exists {
		log.Println("here1")
		return nil
	}

	if _, exists := d.yearConfig[year].Modifiers[languageName]; !exists {
		return nil
	}

	return &types.AOCSubmissionModifier{
		LanguageName:       languageName,
		ModifierDecPercent: d.yearConfig[year].Modifiers[languageName],
	}
}

func getUserSubmissionsByFilter(db *sql.DB, filter string, yearConfig *map[int]YearConfig, args ...any) ([]*types.AOCUserSubmission, error) {

	query := `SELECT 
			day,
			year,
			submission_url,
			language_name,
			user_id,
			id
		FROM modifier_submission`
	if len(filter) != 0 {
		query += " WHERE " + filter
	}

	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, err
	}

	output := []*types.AOCUserSubmission{}

	for rows.Next() {
		rowData := &types.AOCUserSubmission{}
		var dayString string

		err = rows.Scan(&dayString, &rowData.Year, &rowData.SubmissionUrl, &rowData.LanguageName, &rowData.AocUserId, &rowData.Id)
		if err != nil {
			log.Println(err)
			continue
		}

		if len(dayString) == 0 {
			continue
		}
		s := strings.Split(dayString, "d")

		if len(s) != 2 {
			log.Printf("Got invalid day format: %s\n", dayString)
			continue
		}

		i1, err := strconv.Atoi(s[0])
		if err != nil {
			continue
		}
		rowData.Date = i1

		switch s[1] {
		case "1":
			rowData.Star = 1
		case "2":
			rowData.Star = 2
		default:
			log.Printf("Got invalid day format: %s\n", dayString)
			continue
		}

		if config, exists := (*yearConfig)[rowData.Year]; exists {
			if v, exists := config.Modifiers[rowData.LanguageName]; exists {
				rowData.ModifierDecPercent = v
				goto MODIFIER_SET
			}

		}
		rowData.ModifierDecPercent = 0
	MODIFIER_SET:

		output = append(output, rowData)
	}

	return output, nil
}
