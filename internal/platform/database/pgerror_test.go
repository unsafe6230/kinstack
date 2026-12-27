package database

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/lib/pq"
	"github.com/lib/pq/pqerror"
)

func TestSQLStateAndViolationHelpersForPGConn(t *testing.T) {
	cases := []struct {
		name       string
		code       string
		unique     bool
		foreignKey bool
		check      bool
	}{
		{name: "unique", code: codeUniqueViolation, unique: true},
		{name: "foreign key", code: codeForeignKeyViolation, foreignKey: true},
		{name: "check", code: codeCheckViolation, check: true},
		{name: "other", code: "23502"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := &pgconn.PgError{
				Code:           tc.code,
				ConstraintName: "some_constraint",
				Message:        "some message",
			}
			if got := SQLState(err); got != tc.code {
				t.Fatalf("SQLState = %q, want %q", got, tc.code)
			}
			if got := IsUniqueViolation(err); got != tc.unique {
				t.Fatalf("IsUniqueViolation = %v, want %v", got, tc.unique)
			}
			if got := IsForeignKeyViolation(err); got != tc.foreignKey {
				t.Fatalf("IsForeignKeyViolation = %v, want %v", got, tc.foreignKey)
			}
			if got := IsCheckViolation(err); got != tc.check {
				t.Fatalf("IsCheckViolation = %v, want %v", got, tc.check)
			}
			if got := ConstraintName(err); got != "some_constraint" {
				t.Fatalf("ConstraintName = %q, want %q", got, "some_constraint")
			}
			if got := ConstraintMessage(err); got != "some message" {
				t.Fatalf("ConstraintMessage = %q, want %q", got, "some message")
			}
		})
	}
}

func TestSQLStateAndViolationHelpersForPQ(t *testing.T) {
	cases := []struct {
		name       string
		code       string
		unique     bool
		foreignKey bool
		check      bool
	}{
		{name: "unique", code: codeUniqueViolation, unique: true},
		{name: "foreign key", code: codeForeignKeyViolation, foreignKey: true},
		{name: "check", code: codeCheckViolation, check: true},
		{name: "other", code: "23502"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := &pq.Error{
				Code:       pqerror.Code(tc.code),
				Constraint: "some_constraint",
				Message:    "some message",
			}
			if got := SQLState(err); got != tc.code {
				t.Fatalf("SQLState = %q, want %q", got, tc.code)
			}
			if got := IsUniqueViolation(err); got != tc.unique {
				t.Fatalf("IsUniqueViolation = %v, want %v", got, tc.unique)
			}
			if got := IsForeignKeyViolation(err); got != tc.foreignKey {
				t.Fatalf("IsForeignKeyViolation = %v, want %v", got, tc.foreignKey)
			}
			if got := IsCheckViolation(err); got != tc.check {
				t.Fatalf("IsCheckViolation = %v, want %v", got, tc.check)
			}
			if got := ConstraintName(err); got != "some_constraint" {
				t.Fatalf("ConstraintName = %q, want %q", got, "some_constraint")
			}
			if got := ConstraintMessage(err); got != "some message" {
				t.Fatalf("ConstraintMessage = %q, want %q", got, "some message")
			}
		})
	}
}

func TestHelpersUnwrapWrappedErrors(t *testing.T) {
	cases := []struct {
		name string
		err  error
	}{
		{
			name: "pgconn",
			err: fmt.Errorf("wrapped: %w", &pgconn.PgError{
				Code:           codeUniqueViolation,
				ConstraintName: "users_email_active_idx",
				Message:        "duplicate key",
			}),
		},
		{
			name: "pq",
			err: fmt.Errorf("wrapped: %w", &pq.Error{
				Code:       pqerror.Code(codeUniqueViolation),
				Constraint: "users_email_active_idx",
				Message:    "duplicate key",
			}),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if !IsUniqueViolation(tc.err) {
				t.Fatal("IsUniqueViolation = false, want true")
			}
			if got := ConstraintName(tc.err); got != "users_email_active_idx" {
				t.Fatalf("ConstraintName = %q, want %q", got, "users_email_active_idx")
			}
			if got := ConstraintMessage(tc.err); got != "duplicate key" {
				t.Fatalf("ConstraintMessage = %q, want %q", got, "duplicate key")
			}
		})
	}
}

func TestHelpersHandleNilAndNonPQErrors(t *testing.T) {
	errs := []error{nil, errors.New("plain error"), fmt.Errorf("wrapped: %w", errors.New("plain"))}
	for _, err := range errs {
		if got := SQLState(err); got != "" {
			t.Fatalf("SQLState(%v) = %q, want empty", err, got)
		}
		if IsUniqueViolation(err) {
			t.Fatalf("IsUniqueViolation(%v) = true, want false", err)
		}
		if IsForeignKeyViolation(err) {
			t.Fatalf("IsForeignKeyViolation(%v) = true, want false", err)
		}
		if IsCheckViolation(err) {
			t.Fatalf("IsCheckViolation(%v) = true, want false", err)
		}
		if got := ConstraintName(err); got != "" {
			t.Fatalf("ConstraintName(%v) = %q, want empty", err, got)
		}
		if got := ConstraintMessage(err); got != "" {
			t.Fatalf("ConstraintMessage(%v) = %q, want empty", err, got)
		}
	}
}
