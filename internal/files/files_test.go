package files_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/TajAlasfiyaa/markaz/internal/account"
	"github.com/TajAlasfiyaa/markaz/internal/files"
	"github.com/TajAlasfiyaa/markaz/internal/testdb"
)

func TestAllowedMIME(t *testing.T) {
	for _, ct := range []string{"image/jpeg", "image/png", "image/webp", "application/pdf"} {
		if !files.Allowed(ct) {
			t.Errorf("Allowed(%q) = false, want true", ct)
		}
	}
	for _, ct := range []string{"", "text/html", "application/javascript", "application/octet-stream"} {
		if files.Allowed(ct) {
			t.Errorf("Allowed(%q) = true, want false", ct)
		}
	}
}

func TestSaveDuplicateAndIsolation(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	accounts := account.NewStore(pool)
	u1, err := accounts.Signup(ctx, account.SignupInput{
		CenterName: "مركز أ", OwnerPhone: "0912345678", Email: "a@example.com", Password: "a-long-password",
	}, true)
	if err != nil {
		t.Fatal(err)
	}
	u2, err := accounts.Signup(ctx, account.SignupInput{
		CenterName: "مركز ب", OwnerPhone: "0912345679", Email: "b@example.com", Password: "a-long-password",
	}, true)
	if err != nil {
		t.Fatal(err)
	}

	st := files.NewStore(pool, t.TempDir())
	if _, err := st.Save(ctx, u1.TenantID, 0, files.KindReceipt, "text/html", []byte("<b>no</b>")); err == nil {
		t.Fatal("disallowed MIME type accepted")
	}

	payload := []byte("fake-png-bytes-12345")
	first, err := st.Save(ctx, u1.TenantID, 0, files.KindIDDocument, "image/png", payload)
	if err != nil {
		t.Fatal(err)
	}
	if first.Duplicate {
		t.Fatal("first upload flagged as duplicate")
	}

	// Same tenant uploading the same bytes is flagged as duplicate.
	dup, err := st.Save(ctx, u1.TenantID, 0, files.KindReceipt, "image/png", payload)
	if err != nil {
		t.Fatal(err)
	}
	if !dup.Duplicate {
		t.Fatal("same-tenant re-upload not flagged as duplicate")
	}

	// Another tenant uploading identical bytes is not flagged as duplicate.
	other, err := st.Save(ctx, u2.TenantID, 0, files.KindReceipt, "image/png", payload)
	if err != nil {
		t.Fatal(err)
	}
	if other.Duplicate {
		t.Fatal("cross-tenant upload leaked duplicate detection")
	}

	// Tenant A reads its own file; Tenant B cannot read Tenant A's file.
	path, ct, err := st.Path(ctx, u1.TenantID, first.ID)
	if err != nil || ct != "image/png" {
		t.Fatalf("tenant A path: %q %q %v", path, ct, err)
	}
	raw, err := os.ReadFile(path)
	if err != nil || string(raw) != string(payload) {
		t.Fatalf("stored bytes mismatch: %q %v", string(raw), err)
	}
	if _, _, err := st.Path(ctx, u2.TenantID, first.ID); !errors.Is(err, files.ErrNotFound) {
		t.Fatalf("tenant B read tenant A file: %v", err)
	}

	// SubscriptionReceiptPath only exposes KindSubscription, never student documents or receipts.
	if _, _, err := st.SubscriptionReceiptPath(ctx, first.ID); !errors.Is(err, files.ErrNotFound) {
		t.Fatalf("admin subscription receipt path exposed student ID document: %v", err)
	}
	if _, _, err := st.SubscriptionReceiptPath(ctx, dup.ID); !errors.Is(err, files.ErrNotFound) {
		t.Fatalf("admin subscription receipt path exposed course receipt: %v", err)
	}
	sub, err := st.Save(ctx, u1.TenantID, 0, files.KindSubscription, "application/pdf", []byte("%PDF-1.4"))
	if err != nil {
		t.Fatal(err)
	}
	subPath, subCT, err := st.SubscriptionReceiptPath(ctx, sub.ID)
	if err != nil || subCT != "application/pdf" || subPath == "" {
		t.Fatalf("subscription receipt path: %q %q %v", subPath, subCT, err)
	}
}
