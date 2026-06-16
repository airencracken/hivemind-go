package crypto

import (
	"testing"
)

func TestEncryptDecrypt(t *testing.T) {
	plaintext := "Hello, World! This is a test message."
	password := "testpassword123"

	encrypted, err := Encrypt(plaintext, password)
	if err != nil {
		t.Fatalf("Encrypt() error = %v", err)
	}

	if encrypted == "" {
		t.Fatal("Encrypt() returned empty string")
	}

	if encrypted == plaintext {
		t.Fatal("Encrypted text equals plaintext")
	}

	decrypted, err := Decrypt(encrypted, password)
	if err != nil {
		t.Fatalf("Decrypt() error = %v", err)
	}

	if decrypted != plaintext {
		t.Errorf("Decrypt() = %q, want %q", decrypted, plaintext)
	}
}

func TestEncryptDecrypt_WrongPassword(t *testing.T) {
	plaintext := "secret data"
	encrypted, err := Encrypt(plaintext, "correct_password")
	if err != nil {
		t.Fatalf("Encrypt() error = %v", err)
	}

	_, err = Decrypt(encrypted, "wrong_password")
	if err == nil {
		t.Fatal("Expected error with wrong password, got nil")
	}
}

func TestEncryptDecrypt_Empty(t *testing.T) {
	plaintext := ""
	encrypted, err := Encrypt(plaintext, "password")
	if err != nil {
		t.Fatalf("Encrypt() error = %v", err)
	}

	decrypted, err := Decrypt(encrypted, "password")
	if err != nil {
		t.Fatalf("Decrypt() error = %v", err)
	}

	if decrypted != plaintext {
		t.Errorf("Decrypt() = %q, want %q", decrypted, plaintext)
	}
}

func TestEncryptDecrypt_LongText(t *testing.T) {
	plaintext := ""
	for i := 0; i < 10000; i++ {
		plaintext += "Lorem ipsum dolor sit amet. "
	}

	encrypted, err := Encrypt(plaintext, "password")
	if err != nil {
		t.Fatalf("Encrypt() error = %v", err)
	}

	decrypted, err := Decrypt(encrypted, "password")
	if err != nil {
		t.Fatalf("Decrypt() error = %v", err)
	}

	if decrypted != plaintext {
		t.Errorf("Decrypt() mismatch for long text")
	}
}

func TestDecrypt_InvalidBase64(t *testing.T) {
	_, err := Decrypt("not-base64!!!", "password")
	if err == nil {
		t.Fatal("Expected error with invalid base64, got nil")
	}
}

func TestDecrypt_TooShort(t *testing.T) {
	_, err := Decrypt("short", "password")
	if err == nil {
		t.Fatal("Expected error with short ciphertext, got nil")
	}
}

func TestEncrypt_DifferentIV(t *testing.T) {
	plaintext := "same text"
	enc1, _ := Encrypt(plaintext, "password")
	enc2, _ := Encrypt(plaintext, "password")

	if enc1 == enc2 {
		t.Fatal("Two encryptions of same text should produce different outputs (random IV)")
	}
}

func TestDecrypt_TamperedData(t *testing.T) {
	plaintext := "tamper test"
	encrypted, err := Encrypt(plaintext, "password")
	if err != nil {
		t.Fatalf("Encrypt() error = %v", err)
	}

	tampered := encrypted[:len(encrypted)-2] + "XX"
	_, err = Decrypt(tampered, "password")
	if err == nil {
		t.Fatal("Expected error with tampered data, got nil")
	}
}
