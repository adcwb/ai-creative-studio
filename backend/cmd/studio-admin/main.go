// studio-admin provides offline administrative operations (migrations, initial super_admin bootstrap, KEK rotation).
package main

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/adcwb/ai-creative-studio/backend/internal/domain/iam"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/crypto"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/envelope"
	"github.com/adcwb/ai-creative-studio/backend/internal/infra/postgres"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/deployconfig"
	"github.com/adcwb/ai-creative-studio/backend/internal/platform/diagnostics"
)

var (
	errUnknownCommand  = errors.New("unknown subcommand")
	errInvalidArgument = errors.New("invalid argument")
)

type bootstrapStore interface {
	BootstrapAdmin(ctx context.Context, input postgres.BootstrapAdminInput) (*iam.User, error)
}

func main() {
	diagnostics.Configure("studio-admin")
	if err := runCLI(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(1)
	}
}

func runCLI(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		printUsage(stderr)
		return errors.New("subcommand required: migrate | migrate-media | bootstrap-admin | rotate-kek")
	}
	switch args[0] {
	case "migrate":
		return runMigrate(ctx, args[1:], stdout, stderr)
	case "migrate-media":
		return runMigrateMedia(ctx, args[1:], stdout, stderr)
	case "bootstrap-admin":
		return runBootstrapAdmin(ctx, args[1:], stdin, stdout, stderr, nil)
	case "rotate-kek":
		return runRotateKEK(ctx, args[1:], stdout, stderr)
	case "-h", "--help", "help":
		printUsage(stdout)
		return nil
	default:
		printUsage(stderr)
		return fmt.Errorf("%w: %s", errUnknownCommand, args[0])
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: studio-admin <migrate|migrate-media|bootstrap-admin|rotate-kek> [flags]")
}

func runMigrate(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("migrate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := deployconfig.Load(); err != nil {
		return err
	}
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return postgres.ErrMissingDatabaseURL
	}
	runCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	pool, err := postgres.OpenPool(runCtx, dsn, 4)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := postgres.Migrate(runCtx, pool); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "migrations applied successfully")
	return nil
}

func runBootstrapAdmin(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, storeOverride bootstrapStore) error {
	fs := flag.NewFlagSet("bootstrap-admin", flag.ContinueOnError)
	fs.SetOutput(stderr)
	emailRaw := fs.String("email", "", "super_admin email")
	displayNameRaw := fs.String("display-name", "", "super_admin display name")
	employeeNoRaw := fs.String("employee-no", "", "optional employee number")
	passwordEnv := fs.String("password-env", "STUDIO_ADMIN_PASSWORD", "env var holding initial super_admin password")
	passwordStdin := fs.Bool("password-stdin", false, "read initial super_admin password from stdin")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*emailRaw) == "" || strings.TrimSpace(*displayNameRaw) == "" {
		return fmt.Errorf("%w: --email and --display-name are required", errInvalidArgument)
	}

	email, err := iam.NormalizeEmail(*emailRaw)
	if err != nil {
		return err
	}
	displayName, err := iam.ValidateDisplayName(*displayNameRaw)
	if err != nil {
		return err
	}
	var empPtr *string
	if strings.TrimSpace(*employeeNoRaw) != "" {
		v := strings.TrimSpace(*employeeNoRaw)
		empPtr, err = iam.ValidateEmployeeNo(&v)
		if err != nil {
			return err
		}
	}

	pw, err := readBootstrapPassword(*passwordStdin, *passwordEnv, stdin)
	if err != nil {
		return err
	}
	if err := iam.ValidatePassword(pw); err != nil {
		return err
	}

	hasher := crypto.NewArgon2Hasher()
	pwHash, err := hasher.Hash(pw)
	pwBytes := []byte(pw)
	clear(pwBytes)
	if err != nil {
		return err
	}

	runCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	store := storeOverride
	if store == nil {
		if err := deployconfig.Load(); err != nil {
			return err
		}
		dsn := os.Getenv("DATABASE_URL")
		if dsn == "" {
			return postgres.ErrMissingDatabaseURL
		}
		pool, err := postgres.OpenPool(runCtx, dsn, 4)
		if err != nil {
			return err
		}
		defer pool.Close()
		store = postgres.NewIAMRepo(pool)
	}

	user, err := store.BootstrapAdmin(runCtx, postgres.BootstrapAdminInput{
		Email:        email,
		DisplayName:  displayName,
		EmployeeNo:   empPtr,
		PasswordHash: pwHash,
	})
	if err != nil {
		return err
	}

	fmt.Fprintf(stdout, "super_admin bootstrapped: id=%s email=%s dept=%s\n", user.ID, user.Email, iam.RootDepartmentID)
	return nil
}

func readBootstrapPassword(fromStdin bool, envName string, stdin io.Reader) (string, error) {
	if fromStdin {
		if stdin == nil {
			return "", fmt.Errorf("%w: stdin unavailable for --password-stdin", errInvalidArgument)
		}
		reader := bufio.NewReader(stdin)
		line, err := reader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", fmt.Errorf("read password from stdin: %w", err)
		}
		pw := strings.TrimRight(line, "\r\n")
		if pw == "" {
			return "", fmt.Errorf("%w: password from stdin is empty", errInvalidArgument)
		}
		return pw, nil
	}
	envKey := strings.TrimSpace(envName)
	if envKey == "" {
		envKey = "STUDIO_ADMIN_PASSWORD"
	}
	pw := os.Getenv(envKey)
	if pw == "" {
		return "", fmt.Errorf("%w: password not set in env %s (or pass --password-stdin)", errInvalidArgument, envKey)
	}
	return pw, nil
}

func runRotateKEK(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("rotate-kek", flag.ContinueOnError)
	fs.SetOutput(stderr)
	newKeyID := fs.String("new-key-id", "", "target key_id")
	oldKeyID := fs.String("old-key-id", "", "previous key_id (optional)")
	oldKEKEnv := fs.String("old-kek-env", "STUDIO_OLD_KEK_BASE64", "env var holding base64 previous 32-byte KEK")
	if err := fs.Parse(args); err != nil {
		return err
	}
	targetKeyID := strings.TrimSpace(*newKeyID)
	if targetKeyID == "" {
		return fmt.Errorf("%w: --new-key-id is required", errInvalidArgument)
	}

	newKEK, err := envelope.LoadKEK()
	if err != nil {
		return err
	}
	defer clear(newKEK)

	if err := deployconfig.Load(); err != nil {
		return err
	}
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return postgres.ErrMissingDatabaseURL
	}

	keyring := envelope.Keyring{
		targetKeyID: newKEK,
	}
	if prevRaw := strings.TrimSpace(os.Getenv(strings.TrimSpace(*oldKEKEnv))); prevRaw != "" {
		prevKey, err := base64.StdEncoding.DecodeString(prevRaw)
		if err != nil || len(prevKey) != envelope.KeySize {
			return envelope.ErrInvalidKey
		}
		defer clear(prevKey)
		prevID := strings.TrimSpace(*oldKeyID)
		if prevID == "" {
			return fmt.Errorf("%w: --old-key-id is required when %s is set", errInvalidArgument, *oldKEKEnv)
		}
		keyring[prevID] = prevKey
	}

	runCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	pool, err := postgres.OpenPool(runCtx, dsn, 4)
	if err != nil {
		return err
	}
	defer pool.Close()

	rotated, hasPhase2Tables, err := postgres.RotatePhase2KEK(runCtx, pool, keyring, newKEK, targetKeyID)
	if err != nil {
		return err
	}
	if !hasPhase2Tables {
		fmt.Fprintln(stdout, "0 records rotated (phase 2 credential tables not yet present)")
		return nil
	}
	fmt.Fprintf(stdout, "rotated %d encrypted credential records to key_id=%s\n", rotated, targetKeyID)
	return nil
}
