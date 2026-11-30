### Android Settings: the bind card writes the port, and stops claiming the host

The card used to carry a LAN switch beside the port field, and pressing Set wrote
both: the port from the field, and the host from the switch — anything not
loopback was treated as a wildcard bind. That made an unrelated consequence
travel with an unrelated edit: an operator who changed `20130` to `20131`
silently changed who could reach the gateway, and an operator who never touched
the switch had a host written on their behalf every time they set a port.

The switch is gone. The card now writes only the port, and leaves the host
exactly as it was — a wildcard bind stays wildcard, a loopback bind stays
loopback. What the gateway listens on is still reported on Home, in the Addresses
card, because that is the screen that answers "what can reach this" and the
operator was reading the answer there anyway.
