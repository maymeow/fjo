- `fjo run rerun`, `run cancel` and `run delete` print their success
  confirmation on stderr only when stderr is a terminal, matching other
  mutation commands (scripts stay quiet on success).
