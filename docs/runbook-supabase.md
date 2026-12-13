# Host Loomspan Auth and Postgres in one Supabase project

Use one dedicated hosted Supabase project per Full Cloud installation. You configure the project's sign-in, companion OAuth, and database access. Apply the auth SQL in step 3 before startup. The Loomspan Go backend applies its own application database migrations during startup.

**Who needs access?** The operator uses [Supabase MCP](https://supabase.com/docs/guides/getting-started/mcp) to provision the project and, with project-scoped database tools, run SQL. Use the dashboard for Auth settings missing from the connected tools, including email templates, SMTP, OAuth and hook selection. If database tools are unavailable, verify the project reference in the dashboard before using its SQL Editor.

End users sign in to Loomspan through Supabase Auth. They need no Supabase dashboard access or administrative MCP connection. Their companions connect to **Loomspan MCP**. Loomspan checks application permissions for each operation. The token audience identifies the intended service, while database grants and row security protect the tables against direct access.

## 1. Choose the installation hostname and create the project

Choose the public HTTPS hostname you will pass to the K3s installer. The examples below use `cloud.example.com`. Substitute your actual hostname in all three places.

| Setting | Example value |
| --- | --- |
| Supabase Auth Site URL | `https://cloud.example.com` |
| OAuth audience in the Loomspan auth SQL | `https://cloud.example.com/mcp` |
| K3s installer `--hostname` | `cloud.example.com` |

Create the hosted project and record its project URL, exact Auth issuer (normally `https://<project-ref>.supabase.co/auth/v1`), and `sb_publishable_…` key. The browser uses the publishable key. Store the database password separately for the backend.

## 2. Configure browser sign-in

1. In **Authentication → URL Configuration**, enter the Cloud origin as the **Site URL**.
2. Enable the email provider and **Confirm Email**. Use an active asymmetric JWT signing key. Every enabled sign-in method must verify the user's email address.
3. Choose how Supabase will send email. Keep your existing SMTP provider if you have one. The [built-in mailer](https://supabase.com/docs/guides/auth/auth-smtp) only sends to project team members. Configure custom SMTP if you need other recipients or the dashboard requires it to edit templates. [Brevo is one option](#optional-set-up-brevo).
4. In **Authentication → Sign In / Providers → Email**, enable email OTP and set **Email OTP length** to six digits. Under **Authentication → Emails → Templates**, edit both **Confirm sign up** and **Magic link or OTP**. Replace the sign-in link in each body with a code, for example `<p>Enter this code in the Loomspan Console: <strong>{{ .Token }}</strong></p>`. Save and reopen both templates.

### Optional: Set up Brevo

Supabase Auth generates and verifies the codes. Brevo delivers the messages. Only Supabase needs the SMTP credentials.

1. [Create a Brevo account](https://www.brevo.com/) or sign in. Complete account verification and check that [transactional email](https://help.brevo.com/hc/en-us/articles/7924908994450-Send-transactional-emails-using-Brevo-SMTP) is active.
2. [Add a sender](https://help.brevo.com/hc/en-us/articles/208836149-Create-a-new-sender-From-name-and-From-email) with a display name such as `Loomspan` and an address you control. Complete any mailbox verification. If you manage the domain, follow [Brevo's domain authentication steps](https://help.brevo.com/hc/en-us/articles/12163873383186-Authenticate-your-domain-with-Brevo-Brevo-code-DKIM-DMARC) with your DNS provider.
3. In Brevo's **SMTP & API → SMTP**, note the SMTP login and [generate an SMTP key](https://help.brevo.com/hc/en-us/articles/7959631848850-Create-and-manage-your-SMTP-keys) named for this project. Store it in a password manager when it appears. Keep it out of chat, logs and the repository.
4. In the intended Supabase project, open **Authentication → Emails → SMTP Settings**, enable custom SMTP and save these values.

   | Supabase field | Value |
   | --- | --- |
   | Sender email address and name | Verified Brevo sender address and display name |
   | Host and port | `smtp-relay.brevo.com` and `587` |
   | Username | SMTP login shown by Brevo, which can differ from the sender address |
   | Password | Dedicated SMTP key. Account passwords and API keys won't work. |

5. Finish the six-digit template settings above. Request a code for a mailbox you control using Supabase Auth's `signInWithOtp({ email })` or the installed Console. A new address can create an Auth user. Confirm a six-digit code arrived in the inbox. After completing sign-up, sign out and request another code to test the returning-user template.

If delivery fails, compare **Supabase → Logs → Auth** with Brevo's transactional logs at the request time. For `525 5.7.1 Unauthorized IP address`, match Brevo's blocked SMTP event to the project key and test time. Follow [Brevo's IP authorization guide](https://help.brevo.com/hc/en-us/articles/5740111683858-Authorize-and-block-IP-addresses-for-API-and-SMTP-security) to authorize only the verified Supabase sending IP, then retry. The SMTP connection originates from hosted Supabase, so adding your development machine's IP won't help.

#### Ask your companion to walk you through Brevo

```text
Help me set up sign-in email for my Loomspan development project using the optional Brevo section of the Supabase runbook. First check whether I already have an SMTP provider and confirm the target Supabase project. If I need a provider, offer Brevo and wait for my choice.

Walk me through one step at a time. Use Supabase MCP where supported and the dashboard for the remaining settings. Guide me through Brevo signup, account activation, sender verification and any required DNS records. Let me complete verification and enter the dedicated SMTP key directly in Supabase. Never ask me to paste credentials or verification codes into chat.

Configure and recheck the six-digit OTP setting and both email templates. Confirm the test address with me before sending. Explain that a first request may create an Auth user. Check delivery without revealing the code. If Brevo blocks an IP, help me identify the matching event before I authorize it. Keep IP restrictions enabled. Report which signup and returning-user checks passed and which still need the running Console.
```

## 3. Configure companion OAuth and consent

Dynamic registration lets a companion obtain its own OAuth client ID and register a callback without an operator provisioning each client. Registration alone grants no application access. Anyone can register a convincing client name, so approve only connections you initiated and recognize. [Supabase OAuth token security](https://supabase.com/docs/guides/auth/oauth-server/token-security)

1. Enable **OAuth Server** and **dynamic client registration**. Set the authorization path to `/oauth/consent`. The Cloud UI serves that page. Dedicate this project's OAuth server to this installation's MCP endpoint. [Supabase OAuth setup](https://supabase.com/docs/guides/auth/oauth-server/getting-started)
2. In the [Loomspan auth SQL](../platform/deploy/k3s/supabase-cloud-auth.sql), replace the example audience literal with the exact public MCP URL from step 1 for this execution. Run the complete script as the project operator through Supabase MCP or the project's SQL Editor. It creates the access-token hook and the function that looks up the companion name for a pending consent request.
3. In **Authentication → Auth Hooks**, add the **Customize Access Token (JWT) Claims** hook (also called **Custom Access Token**). Choose **Postgres**, schema `loomspan_auth`, function `custom_access_token_hook`. Save and reopen the hook to confirm it is enabled. This assigns the MCP audience to companion tokens on issue and refresh, while preserving ordinary browser sessions.
4. Enable the Data API. Keep the consent function in the exposed `public` schema, reachable with the publishable key at `/rest/v1/rpc/loomspan_pending_companion_name`. Keep `auth` and `loomspan_auth` outside the exposed schemas. Before Cloud first starts, turn off **Automatically expose new tables** if enabled and check the migration user's default grants so browser roles cannot read or write Loomspan's application tables directly. [Loomspan auth contract and test](../platform/deploy/k3s/README.md#cloud-sign-in-and-companion-oauth) · [Supabase Data API permissions](https://supabase.com/docs/guides/api/securing-your-api)

### First-install checks

Check each new project once and repeat affected checks when its settings, credentials or cluster change. Confirm the saved Auth settings and Data API exposure above. Verify email delivery once when configuring the provider or during first sign-in. After preparing the [database connection](#4-prepare-the-database-connection-for-k3s), check the backend login and grants together from K3s. A routine rebuild against the same project does not require repeating the setup rehearsal.

### Verify default privileges before migration

Turning off automatic table exposure can leave sequence privileges in place. Defaults depend on the role creating each object. If the check below finds unwanted grants, run these statements as the backend migration role in the dedicated project and repeat the check. Omitting `FOR ROLE` targets the current role.

```sql
alter default privileges in schema public
  revoke all privileges on tables from anon, authenticated;
alter default privileges in schema public
  revoke all privileges on sequences from anon, authenticated;
```

From a temporary PostgreSQL client in `loomspan-management`, use the backend's mounted Secret and TLS settings. Run the block together. Confirm the database and role match the intended installation and both client roles show `false` in every permission column. The table deliberately has no RLS so the check isolates grants. Stop before migration if any permission remains. Remove the client pod afterwards.

```sql
begin;
select current_database(), current_user;
create table public.loomspan_table_privilege_check (id integer);
create sequence public.loomspan_sequence_privilege_check;
select rolname,
       has_table_privilege(rolname, 'public.loomspan_table_privilege_check',
         'SELECT, INSERT, UPDATE, DELETE, TRUNCATE, REFERENCES, TRIGGER') as any_table_access,
       has_sequence_privilege(rolname, 'public.loomspan_sequence_privilege_check', 'SELECT') as can_read,
       has_sequence_privilege(rolname, 'public.loomspan_sequence_privilege_check', 'UPDATE') as can_update,
       has_sequence_privilege(rolname, 'public.loomspan_sequence_privilege_check', 'USAGE') as can_use
from pg_roles where rolname in ('anon', 'authenticated');
rollback;
```

Default privilege changes affect future objects only. On an existing installation, audit the grants on existing Loomspan tables and sequences separately.

The backend uses the same PostgreSQL role to migrate and access its application tables. Keep that role as the table owner. Migration 16 enables row level security without client policies, so ordinary client roles cannot read or modify application rows even if granted ordinary data access. Keep table and sequence grants restricted because row policies do not cover `TRUNCATE` or sequence operations.

### Verify Auth before installing Full Cloud

Reopen the saved settings. Check the Site URL, OAuth server, dynamic registration (**Allow Dynamic OAuth Apps**), enabled token hook and complete consent URL `https://<installation-host>/oauth/consent`.

#### Extended Auth diagnostics

Use these checks for troubleshooting or release validation. In the SQL Editor or through project-scoped MCP, run this check as the operator. Expect the exact installation URL ending in `/mcp` for the companion and `authenticated` for the browser. The inputs are synthetic and require no user token.

```sql
select loomspan_auth.custom_access_token_hook(
         '{"claims":{"client_id":"test","aud":"authenticated"}}'
       ) #>> '{claims,aud}' as companion,
       loomspan_auth.custom_access_token_hook(
         '{"claims":{"aud":"authenticated"}}'
       ) #>> '{claims,aud}' as browser;
```

In Bash, set `SUPABASE_URL` to the project URL without a trailing slash and `SUPABASE_PUBLISHABLE_KEY` to its browser key. Use the publishable key for the anonymous consent check. Never substitute an administrative key.

```bash
curl -fsS "${SUPABASE_URL}/auth/v1/.well-known/openid-configuration"
curl -fsS "${SUPABASE_URL}/auth/v1/.well-known/jwks.json"
curl -fsS -w '\nHTTP %{http_code}\n' \
  -H "apikey: ${SUPABASE_PUBLISHABLE_KEY}" -H 'Content-Type: application/json' \
  -d '{"requested_authorization_id":"invalid"}' \
  "${SUPABASE_URL}/rest/v1/rpc/loomspan_pending_companion_name"
```

Check that discovery reports the expected issuer and its registration, authorization and token endpoints, with `S256` support. Confirm the active asymmetric signing key appears in the key set. The invalid consent handle should return HTTP 200 with `[]`. This verifies reachability without disclosing a companion name. A real pending request, consent and token refresh require the running Console.

## 4. Prepare the database connection for K3s

For a fresh project, provision a dedicated login such as `loomspan_backend` with a strong generated password. Use your secure credential provisioning process. Keep the password out of SQL history, command arguments, chat and source control. The role needs no superuser, role creation, database creation or RLS bypass privileges. As the operator, grant the existing login access to the installation database and schema. For the default names, use

```sql
grant connect on database postgres to loomspan_backend;
grant usage, create on schema public to loomspan_backend;
```

Use this same role for the first migration and subsequent backend access. On an existing installation, check object ownership before changing logins.

In **Connect**, choose the direct PostgreSQL endpoint if reachable from the cluster, or the **session pooler** for IPv4 connectivity. Use the listed host, database and port. For a direct connection use `loomspan_backend`. For the hosted session pooler use `loomspan_backend.<project-ref>` on port 5432, preserving the project suffix shown in **Connect**. PostgreSQL reports the unqualified role as `current_user`. [Supabase connection options](https://supabase.com/docs/guides/database/connecting-to-postgres)

Make an installation-specific copy of [cloud.example.yaml](../platform/deploy/k3s/cloud.example.yaml). Fill in `startup.issuer`, `startup.supabase-publishable-key`, and the `startup.postgres` connection fields. Keep TLS mode `verify-full` and use the endpoint hostname from **Connect**. When a CA file is needed, obtain the database CA, set `root-ca-file` to `/etc/loomspan/postgres/ca.crt`, and pass its Secret key name with `--postgres-ca-key`. Keep `password-file` pointing to `/etc/loomspan/postgres/password` and supply the password through the Secret selected by `--postgres-secret`.

After the [K3s namespace and Secret setup](runbook-k3s.md#2-prepare-the-namespaces-and-inputs), run the [default privilege check](#verify-default-privileges-before-migration) with `sslmode=verify-full`. If the client needs the project CA, obtain it from **Database → Settings → SSL configuration**, store it under `ca.crt` alongside the `password` key and use the mounted file as `sslrootcert`. Keep hostname verification enabled.

## Verify after Cloud starts

- Open the Cloud Site URL, request an email code, enter it and confirm that the signed-in application picker appears. An empty list is expected for a new user without applications.
- Connect an MCP companion to the public `/mcp` URL. Check the companion name on the consent screen, approve, and call `list_applications`. A successful call exercises the OAuth settings and the hook as well as Cloud authentication.
- On first migration or after permission changes, check the migrated tables for RLS and review table and sequence grants.
- For release or authorization testing, repeat the call after token refresh. With a disposable application visible through Loomspan, verify that neither the signed-in user nor the companion can read or change its records directly through the Supabase Data API. Keep tokens out of reports.
- If browser sign-in works but the companion receives 401, compare the SQL audience with the installed MCP URL and check that the hook is active. The [issuer verification procedure](../platform/deploy/k3s/README.md#cloud-sign-in-and-companion-oauth) also exercises token refresh.
