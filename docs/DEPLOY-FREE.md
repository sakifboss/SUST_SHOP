# Free demo deploy: Neon + Render + Vercel

This guide puts BD Shop online **for free** so you can show it (for example, to your teacher).
It takes about **45 minutes** the first time. No code changes are needed.

> **Demo only.** Render's free plan deletes uploaded pictures when it restarts, and Vercel's free
> plan does not allow commercial use. For a real shop with real customers, use
> "Deploy on a VPS" in the [README](../README.md).

## The plan

```
Customer's browser
      │
      ▼
 Vercel  (Next.js website)      https://sust-shop-xxx.vercel.app
      │   /api/* and /uploads/* are forwarded to ▼
      ▼
 Render  (Go API, Docker)       https://sust-shop-api.onrender.com
      │
      ▼
 Neon    (PostgreSQL database)
```

The browser only ever talks to Vercel. Vercel forwards `/api` and `/uploads` to Render,
so login cookies and security checks work exactly like on a real server.

| Service | What runs there | Free limit that matters |
|---|---|---|
| [Neon](https://neon.com) | Database | 100 compute-hours per month. It sleeps after 5 min with no queries. |
| [Render](https://render.com) | Go API | Sleeps after 15 min with no visitors (about 1 min to wake up). **Uploaded files are deleted on every sleep, restart or redeploy.** |
| [Vercel](https://vercel.com) | Website | Hobby plan: personal / non-commercial use only. |

You need: a GitHub account (the repo `sakifboss/SUST_SHOP`), and on your PC: Go and Git Bash
(you already have both).

---

## Step 1: Neon (database), 5 minutes

1. Go to **https://neon.com** → **Sign up** → **Continue with GitHub**.
2. Create a project:
   - Project name: `sust-shop`
   - Postgres version: the default (16 or newer is fine)
   - Region: **AWS Asia Pacific (Singapore)**. It is the closest to Bangladesh, and Render will be there too.
3. On the project dashboard click **Connect**.
   - **Turn OFF "Connection pooling".** The address must **not** contain `-pooler`.
     (Database migrations use a lock that does not work through the pooler.)
   - Copy the connection string. It looks like:
     ```
     postgresql://neondb_owner:AbC123...@ep-cool-name-123456.ap-southeast-1.aws.neon.tech/neondb?sslmode=require&channel_binding=require
     ```
   - Save it in a text file on your PC. This is your **DATABASE_URL**. It is a password: never put it on GitHub.
4. (Recommended) **Branches → main → Compute → Edit**: set the size to **0.25 CU** (min and max).
   Smaller compute = your 100 free hours last longer (0.25 CU ≈ 400 hours of running time).

## Step 2: Create the tables and your admin account (from your PC), 5 minutes

Render's free plan has no shell, so you do this once from your own PC.
Open **PowerShell**:

```powershell
cd C:\Users\HP\Downloads\SUST_SHOP\services\api
$env:DATABASE_URL = "postgresql://...paste your Neon string here..."

go run ./cmd/admin migrate up
go run ./cmd/admin migrate status
```

`migrate up` prints `applied 2 migration(s)`. `migrate status` must show both lines
(`00001  00001_init.sql ...` and `00002  00002_payments_order_created_idx.sql ...`) ending in
`applied <date>`, not `pending`.

Now create your admin login. It asks for a password twice. Use a **new** strong password (12+ characters),
not the one from your local dev setup.

```powershell
go run ./cmd/admin create-admin --email you@example.com --username owner --name "Sakib Hasan"
```

> Do **not** run `seed` against Neon. It saves the product pictures on your PC, not on Render,
> so every product would show a broken image. For demo products use `seed-remote` in Step 6:
> it uploads through the website, so the pictures land on Render.

Close PowerShell when done (so the database password does not stay in that window).

## Step 3: Render (Go API), 10 minutes

1. Go to **https://render.com** → **Get Started** → sign up **with GitHub**.
   Allow Render to see the `SUST_SHOP` repository.
2. **New → Web Service** → pick **sakifboss/SUST_SHOP**.
3. Fill in the form:

   | Field | Value |
   |---|---|
   | Name | `sust-shop-api` (your API URL becomes `https://sust-shop-api.onrender.com`, or similar if the name is taken) |
   | Language | **Docker** |
   | Branch | `main` |
   | Region | **Singapore** |
   | Root Directory | `services/api` |
   | Dockerfile Path | `./Dockerfile` (the default) |
   | Instance Type | **Free** |

4. **Environment Variables** → add these (use **Add from .env** or one by one):

   | Key | Value |
   |---|---|
   | `APP_ENV` | `production` |
   | `PORT` | `8080` |
   | `DATABASE_URL` | your Neon string from Step 1 |
   | `CSRF_SECRET` | a long random string (see below) |
   | `PUBLIC_SITE_URL` | `https://sust-shop-sakib.vercel.app` (your planned Vercel URL; you will check it in Step 5) |

   To make `CSRF_SECRET`, open **Git Bash** and run:
   ```sh
   openssl rand -base64 48
   ```
   Copy the whole output. Never reuse the dev value from `.env.example`; production refuses to start with it.

5. **Advanced → Health Check Path**: `/api/v1/health`
6. Click **Deploy Web Service**. The first build takes 3–6 minutes.
7. When the log shows `Your service is live`, open in your browser:
   ```
   https://sust-shop-api.onrender.com/api/v1/health
   ```
   You must see: `{"data":{"status":"ok"}}`.
   Copy your exact Render URL (top of the Render page). This is your **API URL**.

## Step 4: Vercel (website), 10 minutes

1. Go to **https://vercel.com** → **Sign Up** → **Hobby** → **Continue with GitHub**.
2. **Add New… → Project** → **Import** `sakifboss/SUST_SHOP`.
3. Configure:

   | Field | Value |
   |---|---|
   | Project Name | `sust-shop-sakib` (this decides the URL: `https://sust-shop-sakib.vercel.app`) |
   | Framework Preset | **Next.js** (auto-detected) |
   | Root Directory | click **Edit** → choose `apps/web` |
   | Build / Install commands | leave the defaults |

4. **Environment Variables** (set them **before** the first deploy, because the API address is
   baked in at build time):

   | Key | Value |
   |---|---|
   | `API_INTERNAL_URL` | your Render API URL, e.g. `https://sust-shop-api.onrender.com` (no `/` at the end) |
   | `NEXT_PUBLIC_SITE_URL` | `https://sust-shop-sakib.vercel.app` (no `/` at the end) |

5. Click **Deploy**. It takes 2–4 minutes.
6. When it finishes, look at **Domains** on the project page. That is your real website URL.
7. (Recommended) **Settings → Functions → Function Region** → **Singapore (sin1)** → Save, then
   **Deployments → ⋯ → Redeploy**. Pages load faster because the website then sits next to the API.

## Step 5: Connect the two (very important), 2 minutes

The API only accepts admin actions coming from your exact website address.

1. Compare your real Vercel URL (Step 4.6) with `PUBLIC_SITE_URL` on Render (Step 3.4).
2. If they are different: on Render → **Environment** → change `PUBLIC_SITE_URL` to the exact Vercel URL
   (`https://...vercel.app`, no `/` at the end) → **Save, rebuild, and deploy**.
3. If you changed it, also make `NEXT_PUBLIC_SITE_URL` on Vercel the same, then **Redeploy** on Vercel.

If these two do not match, admin login and every admin button fail with **403**.

## Step 6: Set up the shop, 10 minutes

1. Open `https://<your-project>.vercel.app/admin/login` and log in with the admin you made in Step 2.
2. **Settings**: shop name, phone, WhatsApp number, bKash number, Nagad number, delivery charges
   (inside / outside Dhaka). Make sure the store is **open**. Save.
3. **Demo products in one command** (optional, 2 minutes). On your PC, in PowerShell:
   ```powershell
   cd C:\Users\HP\Downloads\SUST_SHOP\services\api
   go run ./cmd/admin seed-remote --site https://<your-project>.vercel.app --username owner
   ```
   It asks for your admin password, logs in like the browser does, and adds 15 categories and
   30 products with pictures. It only adds what is missing, so running it again is safe.
4. **Your own categories and products** (optional): add them in **Categories** and **Products**,
   with a price, stock and **one picture each**.
   Keep each picture **under 4 MB** (Vercel may reject bigger uploads on the way to the API).
5. Open the shop home page in another browser (or incognito) and do one full test:
   add to cart → checkout → pay with a fake TrxID (e.g. `TEST12345`) → open the tracking link →
   in admin, go to **Payments** → **Verify** → the tracking page shows **Confirmed**.

## Step 7: Keep it awake on the demo day

Render sleeps after 15 minutes without visitors, and **every sleep deletes the uploaded pictures**
(products and payment screenshots; the database rows are kept).

A free pinger keeps it awake:

1. Go to **https://uptimerobot.com** → sign up (free).
2. **New monitor** → type **HTTP(s)** → URL `https://<your-api>.onrender.com/api/v1/health` → interval **5 minutes** → Create.

Each ping also wakes the Neon database, and it then uses about **6 compute-hours per day**.
The free 100 hours last about **2 weeks** of non-stop pinging. So:

- **Turn the monitor ON** 1–2 days before the demo and keep it on during the demo days.
- **Pause it** in UptimeRobot after the demo. Without it, the site still works; the first
  visit after a break just takes about a minute to wake up.

### Demo-day checklist

- [ ] UptimeRobot monitor is **ON** (since the day before).
- [ ] 30 minutes before: open the website; check that product pictures show.
      If pictures are broken, Render restarted. Demo pictures come back with one command
      (your own products' pictures must be re-uploaded in **Admin → Products**):
      ```powershell
      go run ./cmd/admin seed-remote --site https://<your-project>.vercel.app --username owner --refresh-images
      ```
- [ ] Do one test order (Step 6.5) so you know everything works.
- [ ] Don't push new code to GitHub on the demo day: every push redeploys Render and deletes the pictures.

---

## Updating the demo after you change code

Push to `main` on GitHub. Render and Vercel both redeploy **automatically** (2–6 minutes).

If you added a **new migration file**, run it against Neon from your PC first (Step 2: `migrate up`),
**then** push. After every Render redeploy, re-upload the product pictures.

## Troubleshooting

| Problem | Cause → fix |
|---|---|
| Render build fails | Open the Render **Logs** tab. Check Root Directory = `services/api` and Language = Docker. Send me the red lines. |
| Render log: `CSRF_SECRET ...` or `PUBLIC_SITE_URL ...` | Production checks its settings. `CSRF_SECRET` must be your own random value; `PUBLIC_SITE_URL` must start with `https://`. |
| Render log: `connect` / `password authentication failed` | `DATABASE_URL` is wrong. Copy it again from Neon (pooling **off**). No spaces or quotes around it. |
| `/api/v1/health` shows `503` | The API runs but cannot reach Neon. Same fix as above; also check the Neon project is not suspended (Neon dashboard). |
| Website opens but says it can't load products / 500 error | `API_INTERNAL_URL` on Vercel is wrong or Render is still waking up. Wait 1 minute and reload. If you changed `API_INTERNAL_URL`, you must **Redeploy** Vercel. |
| Admin login: **403** | `PUBLIC_SITE_URL` (Render) is not exactly your Vercel URL. Fix it as in Step 5. |
| Admin login: **401** wrong username or password | Run `create-admin` again with a different username (Step 2), or check Caps Lock. 5 wrong tries locks the account for 15 minutes. |
| **429 Too Many Requests** | Rate limit. On Render every visitor looks like the same address, so limits are shared. Wait one minute. |
| Product pictures broken | Render restarted, slept or redeployed and lost the files. Demo products: run `seed-remote ... --refresh-images`. Your own products: re-upload the pictures. |
| Upload fails for a big picture | Use an image under 4 MB (resize or compress it first). |
| Site was fine, now everything fails at month end | A free limit ran out (Neon 100 hours, or Render 750 hours). Neon's dashboard shows usage. It resets next month. |

## Moving to the real server later

When you are ready to sell for real, follow **Deploy on a VPS** in the [README](../README.md)
(for example, an Oracle Cloud Always Free server). The VPS setup has its own database, so the
Neon data is not moved. Set up the shop again from the admin panel.
Then delete the Render service and Vercel project, and pause the UptimeRobot monitor.
