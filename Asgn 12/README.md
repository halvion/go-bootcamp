# instagram clone (final project)

services
- gateway :8080 - single entry point, routes to the others
- user-service :8081 - register, login (jwt), profile, follow / unfollow
- post-service :8082 - image upload + thumbnails, captions + #tags, likes, comments, feed
- notification-service :8083 - stores notifications, pushes them live over websocket

every service has `/metrics` (prometheus) and `/health`, logs with zap.

## run locally (no docker)

uses sqlite files in `./data` and an in-memory cache.

```
./run.sh
```

## run with docker

uses postgres, redis and prometheus (http://localhost:9090).

```
docker compose up --build
```

## api (all through http://localhost:8080)

| method | path | |
|---|---|---|
| POST | /api/v1/users/register | {username, email, password, name} |
| POST | /api/v1/users/login | {username, password} -> {token, user} |
| GET / PUT | /api/v1/users/me | {name?, bio?} |
| GET | /api/v1/users/:id | profile + follower counts |
| POST / DELETE | /api/v1/users/:id/follow | |
| GET | /api/v1/users/:id/followers, /following | |
| POST | /api/v1/posts | multipart: image (jpeg/png), caption |
| GET | /api/v1/posts?userID=&cursor= | posts of a user |
| GET / DELETE | /api/v1/posts/:id | |
| POST / DELETE | /api/v1/posts/:id/like | |
| POST / GET | /api/v1/posts/:id/comments | {text} |
| GET | /api/v1/tags/:tag/posts | |
| GET | /api/v1/feed?cursor=&limit= | home timeline |
| GET | /api/v1/notifications?unread=true | |
| POST | /api/v1/notifications/read | mark all read |
| WS | /api/v1/notifications/ws?token= | live notifications |
| GET | /images/:file | original + _thumb.jpg |

everything except register / login needs `Authorization: Bearer <token>`.
