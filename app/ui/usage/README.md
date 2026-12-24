# nova.ui.usage

Subscription usage per provider account, for the sidebar's rings and popover and for Settings → Usage & cost. It ports `internal/ui/usage`.

- `reporting(app)` lists the accounts to show as `Account`s. Everything else takes one, or its limits, and keeps no state.
- `ring_icon` draws an account's rings; `Account.ring_label` and `Account.ring_tooltip` say what they show.
- `provider_summary` and `window_rows` add children to the open column, which needs a 10 pt gap. They take the width of their bars, since `pkg/ui` has no sizes in percent.
- `reset_time` and the views take a `time.TimeZone`: resets show in local time.

`nova.parity.effects --only usage` compares them with the original.
