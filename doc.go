// Package sagas runs sagas, business operations split into steps. When a step fails, the package undoes the steps that
// ran, but past the pivot it completes the saga instead. Read the [README], [tutorial] and [glossary].
//
// [README]: https://github.com/rilder-almeida/sagas#readme
// [tutorial]: https://github.com/rilder-almeida/sagas/blob/main/docs/tutorial/book-a-trip.md
// [glossary]: https://github.com/rilder-almeida/sagas/blob/main/docs/glossary.md
package sagas
