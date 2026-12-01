package accountsettings

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
)

// MigrationCommand is a maintenance-only volume helper. Legacy values travel
// through stdin, never process arguments, environment variables or stdout.
func MigrationCommand(ctx context.Context, args []string, input io.Reader, output io.Writer) error {
	flags := flag.NewFlagSet("migrate-user-settings", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	user := flags.String("user", "", "account identity")
	home := flags.String("home", "/root/harness/.dsh", "mounted persistent account directory")
	apply := flags.Bool("apply", false, "apply after dry run")
	dryRun := flags.Bool("dry-run", false, "validate without writing")
	if err := flags.Parse(args); err != nil || *user == "" || (*apply && *dryRun) {
		return errors.New("invalid migration helper arguments")
	}
	var fields map[string]string
	d := json.NewDecoder(io.LimitReader(input, 32<<20))
	if d.Decode(&fields) != nil || !errors.Is(d.Decode(new(any)), io.EOF) {
		return errors.New("invalid migration input")
	}
	result, err := Migrate(ctx, *home, *user, fields, *apply)
	if err != nil {
		return err
	}
	return json.NewEncoder(output).Encode(result)
}
