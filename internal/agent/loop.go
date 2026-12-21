package agent

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	pkgagent "github.com/robertpelloni/hermes-agent/pkg/agent"
)

// StartRepl starts the interactive Read-Eval-Print Loop for the agent.
func StartRepl() {
	fmt.Println("Starting Jules Agent REPL...")
	fmt.Println("Type 'exit' or 'quit' to terminate.")

	agent := pkgagent.New(pkgagent.DefaultConfig())
	runRepl(os.Stdin, os.Stdout, func(input string) (string, error) {
		return agent.HandleMessage(context.Background(), "cli", "repl-session-1", input)
	})
}

// runRepl runs the REPL over in/out with handle answering each prompt.
// A final line that arrives without a trailing newline (piped input,
// or Ctrl-D after typing) is still answered: ReadString returns that
// text together with io.EOF, and dropping it lost the user's last
// prompt. EOF itself ends the loop quietly; other read errors are
// reported after any partial line has been handled.
func runRepl(in io.Reader, out io.Writer, handle func(string) (string, error)) {
	reader := bufio.NewReader(in)

	for {
		fmt.Fprint(out, "\n> ")
		raw, err := reader.ReadString('\n')

		input := strings.TrimSpace(raw)
		if input == "exit" || input == "quit" {
			fmt.Fprintln(out, "Shutting down agent loop.")
			return
		}
		if input != "" {
			response, herr := handle(input)
			if herr != nil {
				fmt.Fprintf(out, "\nError: %v\n", herr)
			} else {
				fmt.Fprintf(out, "Jules: %s\n", response)
			}
		}

		if err != nil {
			if err != io.EOF {
				fmt.Fprintf(out, "\nError reading input: %v\n", err)
			}
			return
		}
	}
}
