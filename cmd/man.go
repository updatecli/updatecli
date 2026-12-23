package cmd

import (
	"bytes"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/cpuguy83/go-md2man/v2/md2man"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

var manCmd = &cobra.Command{
	Use:                   "man",
	Short:                 "Generates Updatecli's command line manual",
	SilenceUsage:          true,
	DisableFlagsInUseLine: true,
	Hidden:                true,
	Args:                  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		date := time.Now()
		if epoch := os.Getenv("SOURCE_DATE_EPOCH"); epoch != "" {
			seconds, err := strconv.ParseInt(epoch, 10, 64)
			if err != nil {
				return fmt.Errorf("invalid SOURCE_DATE_EPOCH: %w", err)
			}
			date = time.Unix(seconds, 0).UTC()
		}

		_, err := cmd.OutOrStdout().Write(manPage(cmd.Root(), date))
		return err
	},
}

// Cobra's GenMan links to separate pages for subcommands. Render the whole
// command tree together because packages install only updatecli.1.
func manPage(root *cobra.Command, date time.Time) []byte {
	var page bytes.Buffer
	fmt.Fprintf(&page, "%% %s 1 %q %q %q\n", strings.ToUpper(root.Name()), date.Format(time.DateOnly), root.Name(), root.Short)
	fmt.Fprintf(&page, "# NAME\n%s \\- %s\n\n", root.Name(), root.Short)
	fmt.Fprintf(&page, "# SYNOPSIS\n**%s** [command] [flags]\n\n", root.Name())
	fmt.Fprintf(&page, "# DESCRIPTION\n%s\n\n", strings.TrimSpace(root.Long))
	page.WriteString("# OPTIONS\n\n")
	writeManFlags(&page, root.LocalFlags())
	page.WriteString("# COMMANDS\n\n")
	writeManCommands(&page, root)
	return md2man.Render(page.Bytes())
}

func writeManCommands(page *bytes.Buffer, parent *cobra.Command) {
	for _, cmd := range parent.Commands() {
		if cmd.Hidden {
			continue
		}

		// LocalFlags merges inherited flags before UseLine decides whether to add [flags].
		flags := cmd.LocalFlags()
		fmt.Fprintf(page, "### `%s`\n\n%s\n\n", cmd.UseLine(), cmd.Short)
		writeManFlags(page, flags)
		if cmd.HasExample() {
			fmt.Fprintf(page, "**Examples**\n\n```\n%s\n```\n\n", cmd.Example)
		}
		writeManCommands(page, cmd)
	}
}

func writeManFlags(page *bytes.Buffer, flags *pflag.FlagSet) {
	flags.VisitAll(func(flag *pflag.Flag) {
		if flag.Hidden {
			return
		}
		name := "--" + flag.Name
		if flag.Shorthand != "" {
			name = "-" + flag.Shorthand + ", " + name
		}
		fmt.Fprintf(page, "**%s**\n: %s\n\n", name, flag.Usage)
	})
}
