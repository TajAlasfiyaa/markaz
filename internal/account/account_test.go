package account_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/TajAlasfiyaa/markaz/internal/account"
	"github.com/TajAlasfiyaa/markaz/internal/testdb"
)

func TestValidate(t *testing.T) {
	in := account.SignupInput{CenterName: "  ", OwnerPhone: "", Email: "nope", Password: "short"}
	err := in.Validate()
	var verr *account.ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("want ValidationError, got %v", err)
	}
	for _, f := range []string{"center_name", "owner_phone", "email", "password"} {
		if _, ok := verr.Fields[f]; !ok {
			t.Errorf("field %s not reported", f)
		}
	}

	ok := account.SignupInput{CenterName: " مركز ", OwnerPhone: "0912345678", Email: " Owner@Example.com ", Password: "كلمة-سر-طويلة"}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
	if ok.Email != "owner@example.com" || ok.CenterName != "مركز" {
		t.Errorf("input not normalized: %+v", ok)
	}
}

func TestSignupLoginSession(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	store := account.NewStore(pool)

	in := account.SignupInput{CenterName: "مركز التجربة", OwnerPhone: "0912345678", Email: "owner@example.com", Password: "a-long-password"}
	u, err := store.Signup(ctx, in, false)
	if err != nil {
		t.Fatal(err)
	}
	if u.TenantStatus != account.TenantPending || u.Role != "owner" {
		t.Errorf("new user = %+v", u)
	}

	in.Email = "OWNER@example.com"
	if _, err := store.Signup(ctx, in, false); !errors.Is(err, account.ErrEmailTaken) {
		t.Fatalf("duplicate email: got %v", err)
	}

	if _, err := store.Authenticate(ctx, "owner@example.com", "wrong-password"); !errors.Is(err, account.ErrInvalidCredentials) {
		t.Fatalf("wrong password: got %v", err)
	}
	if _, err := store.Authenticate(ctx, "nobody@example.com", "a-long-password"); !errors.Is(err, account.ErrInvalidCredentials) {
		t.Fatalf("unknown user: got %v", err)
	}
	got, err := store.Authenticate(ctx, " Owner@Example.com", "a-long-password")
	if err != nil || got.ID != u.ID {
		t.Fatalf("login: %+v, %v", got, err)
	}

	token, err := store.CreateSession(ctx, u.ID, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	su, err := store.SessionUser(ctx, token)
	if err != nil || su.TenantName != "مركز التجربة" {
		t.Fatalf("session user: %+v, %v", su, err)
	}
	if err := store.DeleteSession(ctx, token); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SessionUser(ctx, token); !errors.Is(err, account.ErrNoSession) {
		t.Fatalf("after logout: got %v", err)
	}

	expired, err := store.CreateSession(ctx, u.ID, -time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.SessionUser(ctx, expired); !errors.Is(err, account.ErrNoSession) {
		t.Fatalf("expired session: got %v", err)
	}
	if n, err := store.DeleteExpiredSessions(ctx); err != nil || n != 1 {
		t.Fatalf("cleanup removed %d, %v", n, err)
	}
}
