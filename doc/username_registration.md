# Username registration

`POST /api/register` requires `username`, `email`, `password`, and
`password_confirmation`. The username is trimmed, must contain 2–40 Unicode
characters, and is stored as the initial profile username. Usernames are
case-insensitively unique because the database enforces a unique index on
`user_settings.display_name`.

The server validates the username before hashing the password. A duplicate
email or username returns HTTP `409` with the normal JSON error shape. Existing
accounts are unchanged; users can still change their username from Settings.
