# Core model

This level tells you how steps, the pivot and the state work together in one saga. Read its pages in this order:

1. [Book a trip](book-a-trip.md) runs a program that books a flight and a hotel, charges a card and sends an email.
2. [Steps and compensations](steps-and-compensations.md) explains the parts of a step and which steps the library undoes.
3. [The pivot](the-pivot.md) explains the point of no return and the two zones around it.
4. [Idempotency](idempotency.md) explains why a step method can run twice, and how the idempotency key helps.
