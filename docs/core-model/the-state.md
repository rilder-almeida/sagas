---
tags:
  - state
---

# The state

!!! info "Level: Core model"
    Before this page: [Steps and compensations](steps-and-compensations.md).

This page explains what goes into the [state](../glossary.md#state), which types it can hold, and how each [step](../glossary.md#step) sees it.

## Where each thing goes

The state holds only data. The library records it and copies it, so each value in it must survive an encoding and a decoding. Three kinds of thing go to three places:

- Data of the request and the output of each step go into the state. In the trip, `Route` and `FlightID` are data.
- A shared resource goes into a field of the step. A resource is a value, such as a database client, that the step uses and that is not data. You build it once with the [flow](../glossary.md#flow), and every run uses it. In the trip, the `airline` field of the `flight` step is such a resource.
- A resource of one run, such as a logger that carries the request ID, goes into the context that you pass to `Run`. Each step method gets a context that comes from it.

A client or a function cannot be encoded, so it cannot go into the state. The library gives each copy of the state only the values that the encoding keeps.

## The rules of the state type

The state is a struct. The library copies it and reads it through the `encoding/json/v2` package of Go 1.27. So the state must be plain data that this encoding handles with no help. A field can be:

- A `bool`, an integer other than `uintptr`, a `float32`, a `float64` or a `string`.
- A struct with only exported fields, with no embedded field.
- An array or a slice.
- A map with `string` or integer keys.
- A pointer that does not point at a pointer, a slice or a map.

No type in the state defines its own encoding. That rules out the methods `MarshalJSON`, `UnmarshalJSON`, `MarshalJSONTo`, `UnmarshalJSONFrom`, `MarshalText`, `UnmarshalText` and `AppendText`, and so `time.Time` too. The types `time.Duration`, `jsontext.Value` and `sagas.None` are not allowed either. A time is an `int64` of Unix nanoseconds or an RFC 3339 `string`. A duration is an `int64` of nanoseconds.

A field carries no struct tag other than `sagas`, and only a top-level field carries that one. The tag `sagas:"id"` marks the string field that holds the [execution ID](../glossary.md#execution-id), on one field only. The tag `sagas:"secret"` marks a value that the [journal](../glossary.md#journal) keeps out of its [events](../glossary.md#event). One field cannot carry both. The level [Journal and operations](../journal-and-operations/index.md) covers secret values.

`sagas.New` refuses a state type that breaks a rule. The error names the path of the field and the rule. A list of rules finds the problem at `New`, before the first run. The rejected design encoded a sample value and decoded it again. That design needs a sample for each hard case, and its error names a difference, not a rule. Another rejected design refused every type of the standard library. That list needs upkeep, and it refuses types that pass the round trip unchanged, such as `time.Month`.

Some values pass the type rules, but the encoding refuses them: NaN, an infinity, and a pointer cycle. If such a value is in the state that you pass to `Run`, `Run` returns `sagas.ErrInvalidState` before the run starts. If such a value is in the output of a step, the [commit](../glossary.md#commit) of that output returns `sagas.ErrInvalidState`. Two pointers to one value become two values in a copy.

## How a step sees the state

Each step method gets a copy of the state. The copy holds the state that you passed to `Run`, plus the outputs of the steps that the step waits for, directly or not. It never holds the output of a step that runs at the same time, a [sibling](../glossary.md#sibling).

In a `Sequence`, a later step reads the outputs of the earlier ones. A later output of one type replaces an earlier one. In a `Parallel`, two steps that run at the same time cannot have the same output type: `New` refuses them. So the steps of one run never write the same field at the same time.

An [attempt](../glossary.md#attempt) that does not [succeed](../glossary.md#success) changes nothing. The output of an attempt that succeeds enters the committed state. When the run ends, `Run` writes the committed state back into the value that you passed to it.

## One typed state

A [saga](../glossary.md#saga) has one state type, and every step reads it. The compiler checks that `Run` gets a pointer to the state of the saga. `New` checks every step as it builds the saga. Each step embeds the state type of the saga. Each output has exactly one field of its type in the state, and each step method has the right shape. A wrong [definition](../glossary.md#definition) fails at `New`, before any run. The rejected design passed the output of each step to the steps after it. In a flow of many steps, the outputs have many types, so that design ends in `any` and type assertions. A `map[string]any` is worse, because its errors appear only at run time.

## A rename of a field

The journal names each recorded field by its Go name. If the journal of a saga outlives the process, a rename of a state field leaves the old events with the old name. A reader of the journal then finds both names.
