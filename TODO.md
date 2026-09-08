
### 5. Deployment (when you want to put it online)
- [x] Create a `Dockerfile`
- [x] Learn how to run it with Docker
- [ ] Later: deploy to a free/cheap platform (Railway, Fly.io, Render, VPS…)

#### 5.1. Production avatar and profile-banner CDN
- [ ] Create a private object-storage bucket (Amazon S3, Cloudflare R2, or equivalent) and put a CDN in front of its read path
- [ ] Add authenticated endpoints that issue short-lived presigned uploads; allow only JPEG, PNG, and WebP and enforce separate avatar/banner file-size and dimension limits
- [ ] Upload directly from the browser to object storage with random immutable keys such as `users/{user_id}/avatars/{uuid}.webp` and `users/{user_id}/banners/{uuid}.webp`; never use the original filename as a storage key
- [ ] Add a finalize endpoint that verifies the uploaded object belongs to the authenticated user before updating `avatar_object_key` or `banner_object_key` in `user_settings`
- [ ] Decode and re-encode images server-side or in a worker, strip EXIF/location metadata, reject malformed or oversized images, and generate fixed avatar/banner variants
- [ ] Store only the object key and update/version metadata in PostgreSQL—not image bytes and not a permanent provider URL
- [ ] Serve versioned image variants through the CDN with long immutable cache headers; build the public CDN URL from trusted server configuration
- [ ] Swap the database key only after processing succeeds, then delete the previous object asynchronously so failed uploads cannot break the active profile image
- [ ] Add upload rate limits, authorization tests, content validation tests, default-image fallback, and cleanup for abandoned uploads

### 6. More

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

#### 6.5 forum
- [ ] create a forum tab 
- [ ] 
- [ ] write a extremely simple and backend server relate documentation that require to now into doc folder relate to this task

#### 6.6 change language
- [ ] add change language in left of top right's user icon, now only English option
- [ ] 
- [ ] write a extremely simple and backend server relate documentation that require to now into doc folder relate to this task

#### 6.7 account delete feature
- [ ] add account delete feature, can be delete in setting page, but in delete process should re-enter the user name as a final verify
- [ ] what is in production level admin to delete user, making dashboard for it or other?
- [ ] 
- [ ] write a extremely simple and backend server relate documentation that require to now into doc folder relate to this task

#### 6.8 username
- [ ] make register also require to set a username, not like current one which take the user's name in email
- [ ] 
- [ ] write a extremely simple and backend server relate documentation that require to now into doc folder relate to this task

#### 6.9 version
- [ ] add a version (how production level do?) and create a About tab in left down that will show what about this website and version and most what should be in there
- [ ] and in about also make it a short news like what update in about in each update (also do it in profession way)
- [ ] but don't start to versioning right now, just make this version 0.0.1 (or other way, just make it as first version that now still creating structure)
- [ ] 
- [ ] write a extremely simple and backend server relate documentation that require to now into doc folder relate to this task

#### 6.10 account auto delete
- [ ] add account auto delete for not active for 1 months, and said this in register page
- [ ] 
- [ ] write a extremely simple and backend server relate documentation that require to now into doc folder relate to this task
