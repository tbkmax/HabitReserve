
#### 6.1
- [x] check this is done fully or not: let home page and charts page be usable even if without register and login just work as guest (stored only in the browser's local storage)
- [x] check this is done fully or not: build a profile page which shows: username, created at, do how many time bank session, play time total, work time total, time total (in day, week, month), and also show charts here

#### 6.2
- [x] add the friends page which can show real time progress of friends, and by click friends can shows their profile
- [x] create a default demo friend for all user that have some fake data (in database level) (but in frontend should mark it as demo)
- [x] have friend delete feature (even for demo friends)
- [x] for the adding friends feature is in same tab in friends which it will have searching bar in top and without typing it will display the friends we have and typing will led to searching for new friends and this will also possible to display the friends user already have, but for non-friends search result it will show the icon of sending friends request and show profile, and if it is friends already will have show profile and a icon that show it is already friends, it is sending requirements to became friends, which should be accept to became friends. the looking of friends tab is like card type of each user (user icon + username + show profile button + add friend button/already friend unclickable button) (for the design look at doc/timebank_design.txt)

#### 6.3
- [x] add setting pages, that can: change pw, change username, change email, set on or off for allow to add friends
- [x] add ranking system that base on total time (work time - play time), try to design this ranking system possible to display in real time, and this ranking should be display in profile page in very clear places and update in real time. for counting total time should not consider about the time that timer still not stop. Also need to consider about if user reset. Also consider about the efficient of the server
- [x] have leader board page, that have 3 sub tab of: work time, play time, total time
- [x] This leader board page will display the overall ranking from all user (no matter it is public or private, the different of friend only and private is that other user can't go to their profile and add friends)
- [x] in this leader board it is like game ranking that will display each page 50 user and can change page, each one user in this rank will been show there work_time/play_time/total_time (this should all count there overall time not today or this week or this month)
- [x] make sure page follows doc/DESIGN.txt
- [x] write a extremely simple and backend server relate documentation that require to now into doc folder relate to this task

#### 6.4
- [x] Remove /hello and documentation relate to it
- [x] create a DM system, that will based on user setting of visibility of private/public/friend_only to chat with other user
- [x] this chat system should have feature that check user is read or not, and for not continuos conversation should have simple time stamp
- [x] have real time typing indication like Discord
- [x] This chat should not be a tab, should be a pop up screen when user open it
- [x] user can start a chat in friend tab (add a button to start open DM screen)
- [x] make sure page follows doc/DESIGN.txt
- [x] write a extremely simple and backend server relate documentation that require to now into doc folder relate to this task

#### 6.7 account delete feature
- [x] add account delete feature, can be delete in setting page, but in delete process should re-enter the user name as a final verify
- [x] read TODO 8, and prepare for let admin also can delete user (if no any permissions relate things, don't do anything and check this)
- [x] write a extremely simple and backend server relate documentation that require to now into doc folder relate to this task

#### 6.11 Add a production system-announcement channel
- [x] Replace the fake Announcement friend/DM with a dedicated Updates page in the primary navigation
- [x] Keep announcements separate from users, profiles, friendships, presence, Time Bank, and direct-message conversations
- [x] Make the user-facing feed read-only; publishing and lifecycle actions remain in the separately authenticated admin service
- [x] Store announcements and per-user read receipts durably in PostgreSQL so later registrations can see earlier published notices
- [x] Support draft, scheduled/published, expired, and cancelled lifecycle behavior; omit expiry for notices that must remain in the archive, such as end-of-service information
- [x] Show an independent unread badge for Updates without mixing it into friend-message counts
- [x] Render announcement bodies as text and document the public/admin boundary in `doc/announcements.md`

#### 6.12 Add Login detection and show is friends are online
- [x] show in friends tab's friends cards
- [x] have few conditions: online, offline(show how many day, more than 7 just show 7+)
- [x] use green color to show the word online, and gray color for offline
- [x] for the color and design show follow DESIGN.txt
- [x] write a extremely simple and backend server relate documentation that require to now into doc folder relate to this task

#### 6.13 Add a notification mark in friends tab if someone send DM to user
- [x] Add a notification mark in friends tab if someone send DM to user
- [x] in friends tab itself, the friends who send DM's Message button's right top should also have that mark
- [x] the color choice and design should be follow what in DESIGN.txt

