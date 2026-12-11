# Google Cloud Storage — avatar storage

Profile photos are uploaded to a **GCS bucket** by a service account and
stored in the DB as public object URLs (`https://storage.googleapis.com/
<bucket>/avatar-<userID>.jpg`). Browsers load them straight from Google's CDN.

> Drive was the first attempt, but service accounts have **no personal-Drive
> storage quota** (`storageQuotaExceeded`) — GCS is Google's real bucket
> service and uses the same service account key.

Until the key + bucket below are in place the app **refuses to start** —
photos have no inline fallback (`GCS_SA_KEY_FILE` and `GCS_AVATAR_BUCKET`
are required env vars).

## One-time setup (~5 minutes)

You already did half of this for Drive — the service account
(`clinic-gdrive@clinic-511301.iam.gserviceaccount.com`, key saved as
`gcs/sa.json`) is reused as-is.

### 1. Create the bucket
1. https://console.cloud.google.com/storage → **Create Bucket** (project
   `clinic-511301`).
   - Name: e.g. `clinic-avatars-1021313543454` (must be globally unique;
     appending the project ID is a safe convention).
   - Location: `asia-southeast1` (Singapore — close to PH).
   - Class: **Standard**. Versioning: off.
2. Note the bucket name.

### 2. Give the service account access
Bucket → **Permissions** tab → **Add principal**:
- Principal: `clinic-gdrive@clinic-511301.iam.gserviceaccount.com`
- Role: **Storage Object Admin** (lets it create *and* delete objects —
  deleting covers "replace photo" cleanup).

No need to make the bucket publicly readable: the app sets a per-object
public-read ACL on each upload, so the bucket policy can stay private.

### 3. Point the app at it
In `back/.env.prod`:

```
GCS_SA_KEY_FILE=/app/gcs/sa.json       # already set
GCS_AVATAR_BUCKET=<BUCKET_NAME>        # from step 1
```

Then `./app.sh up-prod` — if the key can't be read or parsed, the app now
refuses to start (avatar storage is a required dependency).

## Verify
Update your own profile photo from the header (avatar → Account Details →
click the picture). Then:
- the new photo appears in the header immediately,
- the bucket now contains `avatar-<your-user-id>.jpg` (Content-Type
  `image/jpeg`),
- the DB row stores a `https://storage.googleapis.com/<bucket>/...` URL
  instead of a `data:image/...` blob.

## Notes
- **Cost**: 5 GB storage + ~1 TB egress free per month — avatars use a
  fraction of a percent of that.
- **Replacing a photo** best-effort deletes the old object.
- To roll back fully: clear the links with
  `UPDATE user_profiles SET avatar = NULL WHERE avatar LIKE
  'https://storage.googleapis.com/%';`, delete the bucket, and delete the
  service account.
