package main

import "testing"

func TestValidateJWTSecret(t *testing.T) {
	tests := []struct {
		name    string
		secret  string
		appEnv  string
		wantErr bool
	}{
		{name: "missing", appEnv: "development", wantErr: true},
		{name: "short development secret allowed", secret: "local", appEnv: "development"},
		{name: "short production secret rejected", secret: "local", appEnv: "production", wantErr: true},
		{name: "production secret of at least 32 bytes accepted", secret: "01234567890123456789012345678901", appEnv: "production"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateJWTSecret(tt.secret, tt.appEnv)
			if (err != nil) != tt.wantErr {
				t.Fatalf("validateJWTSecret() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
