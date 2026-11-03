package db

import "testing"

func TestWithSearchPath(t *testing.T) {
	tests := []struct {
		name, in, want string
		wantErr        bool
	}{
		{
			name: "url without query",
			in:   "postgres://u:p@localhost:5432/markaz",
			want: "postgres://u:p@localhost:5432/markaz?search_path=whatsmeow",
		},
		{
			name: "url keeps other params",
			in:   "postgres://u:p@localhost/markaz?sslmode=disable",
			want: "postgres://u:p@localhost/markaz?search_path=whatsmeow&sslmode=disable",
		},
		{
			name: "url replaces existing search_path",
			in:   "postgresql://localhost/markaz?search_path=public",
			want: "postgresql://localhost/markaz?search_path=whatsmeow",
		},
		{
			name: "keyword form",
			in:   "host=localhost dbname=markaz",
			want: "host=localhost dbname=markaz search_path=whatsmeow",
		},
		{
			name:    "keyword form with search_path",
			in:      "host=localhost search_path=public",
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := WithSearchPath(tt.in, WhatsmeowSchema)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("want error, got %q", got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}
