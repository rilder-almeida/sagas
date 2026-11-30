// Package sagas runs sagas, business operations split into steps. If a run stops before the pivot, the package undoes
// the steps that ran. If an undo does not succeed, the run stops and waits for a person to repair it. Past the pivot,
// the package never undoes. It retries the remaining steps. If the run still stops, it stops incomplete for a person to
// finish. Read the [README], the [site] and the [glossary].
//
// [README]: https://github.com/rilder-almeida/sagas#readme
// [site]: https://rilder-almeida.github.io/sagas/
// [glossary]: https://rilder-almeida.github.io/sagas/latest/glossary/
package sagas
