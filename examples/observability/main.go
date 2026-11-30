// Command observability logs each attempt of a saga as one JSON line with sagas.Slog, prints one span line for each
// attempt and one for the whole run, and then prints each event that an observer got through the event queue.
package main

import "os"

func main() { os.Exit(execute(os.Stdout, os.Stderr)) }
