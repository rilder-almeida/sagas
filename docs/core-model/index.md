# Core model

This level tells you how steps, the pivot and the state work together in one saga. Read its pages in this order:

1. [Book a trip](book-a-trip.md) runs a program that books a flight and a hotel, charges a card and sends an email.
2. [Steps and compensations](steps-and-compensations.md) explains the parts of a step and which steps the library undoes.
3. [The pivot](the-pivot.md) explains the point of no return and the two zones around it.
4. [Idempotency](idempotency.md) explains why a step method can run twice, and how the idempotency key helps.
5. [The state](the-state.md) explains what goes into the state, which types it holds, and how each step sees it.
6. [Run a step only for some requests](conditional-steps.md) shows how to skip a step with `Enabled`.
7. [Isolation](isolation.md) explains the three anomalies of a saga and how to write a countermeasure for each one.
8. [Test a saga](test-a-saga.md) shows how to prove the compensations and the pivot of your own saga with `sagastest`.
