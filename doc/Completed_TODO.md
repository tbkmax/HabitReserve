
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

#### 6.8 ask for username
- [x] make register also require to set a username, not like current one which take the user's name in email
- [x] for any design change should follow what in DESIGN.txt
- [x] write a extremely simple and backend server relate documentation that require to now into doc folder relate to this task

#### 6.10 account auto delete
- [x] add account auto delete for not active for 1 months, and mention this in register page (that 1 months can be change in admin dashboard, when admin set to more than 2 months, register page should not mention this) 
- [x] use the existing activity tracking and separate admin policy surface for the inactivity period
- [x] create a whitelist which will not be deleted overall, with owner controls in the admin service
- [x] protect default demo users from automatic deletion; system announcements remain durable records outside account cleanup
- [x] write a simple backend/server document in `doc/account_auto_delete.md`

#### 6.14 for users profile page that is not friends create a add friends button  
- [x] for users profile page that is not friends create a add friends button
- [x] for the user profile that is already friends, that same button should be change to remove friends button
- [x] write or update a extremely simple and backend server relate documentation that require to now into doc folder relate to this task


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


#### 9.2 On top Timer
- [x] for the time bank program, it will contains a feature that can turn on or off, default will turn on
- [x] that this will create a always on top timer that shows activity time, and has 3 button under that timer
- [x] one button shows icons of start working, and another is start palying
- [x] and middle should have a stop buttons
- [x] also in the setting, user should be possible to set the shortcut key for working and playing (no need for stop, for play timer running, hit start play timer means stop, and when timer is still in that play timer counting and stop state hit paly timer will restart, but in stop play state hit work will start work timer. for work timer just opposite)
- [x] for this timer has 2 color, for playing time it is red, for working time it is blue-ish color
- [x] Design should follow what in DESIGN.txt
- [x] and for mouse hover without pressing ctrl, it will became Transparent (how Transparent can also be do in settings)
- [x] when mouse hover it with ctrl it will be clickable, and if user drag it can move where timer is
- [x] for open and close should store where user set position is in user's local

#### 9.Fix.1 clicking issues/ logic change
- [x] when mouse hover most of time it won't became clickable fast enough,
- [x] I expect when mouse on top of on-top timer(or any of button), it should be clickable if user holding ctrl key, and when user release it will became transparent, and holding ctrl again it will back to clickable again. But current one will require user to hold ctrl first and then moving mouse on to on-top timer, which is not expected
- [x] and sometime even user hold ctrl key it still will not became clickable
- [x] remove the black background color for timer itself, and make the font color changeable in settings
- [x] remove work stop and play button's word, for stop keep that square, for work and play just use color to separate it
- [x] also remove button's background color, just show a transparent background color when hover and click animation, don't let the button always have background color
- [x] remove "IDLE" word in on-top timer, user should be understand state by timer's color, even in stop state if it is work timer it should use work timer's color, same with play
- [x] there is timer lag when I click stop in the web, which the program timer will sync to correct time after around 10 seconds, fix this
- [x] Create a login page for this local program, which I expected user to login to start to using this program (also add register (just redirect user to register page in browser))
- [x] App should be useable only after login

#### 9.Fix.2 UI change
- [x] make the window of the program without that top bar, the windows size should not changeable, and minimize and close app button just do it like discord which don't use Windows' system's one, and no need to show the icon and "Time Bank Tracker" on top. and make the color same as the background color of app itself
- [x]  design Home page better, create some space, reference what in Home page of Time bank web one in web folder, button's UI design and color should also similar to that (but as 9 mention is not aim to replicate web's one, so keep the design compress but not over simplify)
- [x]  add setting to let on-top timer be able to switch between the current one (activity time) or total time

#### 9.Fix.3 minor fix
- [x] remove Server URL in settings (This should be set based on deploy, do it like what production level do. Still make it possible to do local development, but don't let client can change it)
- [x] for the login feature in Time Bank Tracker should not automatically login to the accounts that user login in browser, still ask user to login to the one they want to (the auto login, that every time login in automatically will remain same, the place to change in how user login in browser), also the process should like how Valorant's riot client's broswer login, which broswer should pop up a windwos said it is done and redirect back to program
- [x] in Home page should display user's name
- [x] there is still the time lag between when user press stop and the timer really stop (although that time itself will back to correct time)

#### 9.Fix.4 UI/Minor fix
- [x] in on-top timer tab, also add that user can hide the on-top timer's button (both start and stop) (default button is there)
- [x] in on-top timer tab, make Black outline width, Timer number size, Button icon size also the slider rather than number input
- [x] in on-top timer tab, let user can set weather they want to display hour, minute, second or not (make sure the number display in on-top timer will still maintain middle like what current one)
- [x] in on-top timer tab, add a button to reset all the setting to default one
- [x] check and fix why shortcut didn't works


#### 9.4 Icon
- [x] review both desktop app and web app's UI and the where icon should be put, should be consider in production level
- [x] List out all the size of icon need, and in production place where should I put the ico file at, and is that only one or need different resolution?
- [x] this is for Time Bank Tracker program but also for browser to user, for windows also consider about the resolution issues that windows change size will make the icon blurs' one
- [x] is there any workflow and tools usually use in this case also mention it
- [x] write this requirements into icon.md into doc
- [x] check the icon files is place correctly
- [x] make sure web use these icon correctly
- [x] make sure desktop app use these icon correctly
