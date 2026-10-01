for HabitReserve's users' time log

- start_time
- status (running, finished)
- type (play, work)
- end_time (have time if finished?)
- user_id
- session_id
- duration (have time if finished?)
- app (idle as default, for future feature that record what app user are working on)

for user table

- user_id
- username (This should be unique)
- email (unique)
- password_hash
- created_at
- total_time
- status (counting time or not?)


## not sure
- how to make sure the HabitReserve is sync (when user start a HabitReserve timer, even open another HabitReserve web, it is still same, which will be impossible to start a new session without change of time)
- should write total time into main user table? but how to keep sync if user are in session (if closed that tab and open again)
- is this pattern correct? because is user are starting a HabitReserve timer session, the total will stay changing, recording this for many user is correct pattern? or let this happened on user's side?
- 