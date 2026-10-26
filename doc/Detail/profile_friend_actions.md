# Profile friend actions

Public profile responses include `is_friend` and `can_request_friend` when the viewer is signed in. The profile page uses these values to show an Add friend button for an eligible non-friend and a Remove friend button for an accepted friend.

Adding a friend sends `POST /api/friends/{user_id}`. Removing an accepted friend sends `DELETE /api/friends/{user_id}`. Both routes require the normal authenticated session; the database remains authoritative for request permissions and friendship state.
