# attack-lab (weeks 9-10)
Payload corpus + test runner. Decision: written in **Go** (one language for the security path,
shares the payload format with gateway tests). The runner will hardcode a check that refuses any
target that is not localhost or the Compose network.
