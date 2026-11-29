// Command order runs two orders through parallel steps that each produce their own output.
// The first order runs with no concurrency limit and completes.
// The second order runs with the limit 1, fails its fraud check and compensates the reservation.
package main

import "os"

func main() { os.Exit(execute(os.Stdout, os.Stderr)) }
