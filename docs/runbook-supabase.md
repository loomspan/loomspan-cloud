# Host Loomspan Auth and Postgres in one Supabase project

Use one dedicated hosted Supabase project per Full Cloud installation. You configure the project's sign-in, companion OAuth, and database access. During startup the Loomspan Go backend applies its application database migrations. The auth SQL in step 3 is the part you apply manually.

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
3. Set the email OTP length to six digits. In **Email Templates**, include `{{ .Token }}` in the confirmation and passwordless sign-in messages so both new and returning users receive the code the Console asks for.
4. For a first test, the default hosted mailer can deliver to project team members. Configure custom SMTP before testing with other recipients. [Supabase email delivery](https://supabase.com/docs/guides/auth/auth-smtp)

## 3. Configure companion OAuth and consent

1. Enable **OAuth Server** and **dynamic client registration**. Set the authorization path to `/oauth/consent`. The Cloud UI serves that page. Dedicate this project's OAuth server to this installation's MCP endpoint. [Supabase OAuth setup](https://supabase.com/docs/guides/auth/oauth-server/getting-started)
2. Open the [Loomspan auth SQL](../platform/deploy/k3s/supabase-cloud-auth.sql) in the project's SQL Editor. Replace the example audience literal with the exact public MCP URL from step 1. Run the complete script as the project operator. It creates the access-token hook and the function that looks up the companion name for a pending consent request.
3. In **Authentication → Hooks**, enable the **Custom Access Token Hook** and select `loomspan_auth.custom_access_token_hook`. This assigns the MCP audience to companion tokens on issue and refresh, while preserving ordinary browser sessions.
4. Enable the Data API. Keep the consent function in the exposed `public` schema, reachable with the publishable key at `/rest/v1/rpc/loomspan_pending_companion_name`. Keep `auth` and `loomspan_auth` outside the exposed schemas. Before Cloud first starts, turn off **Automatically expose new tables** if enabled and check the migration user's default grants so browser roles cannot read or write Loomspan's application tables directly. [Loomspan auth contract and test](../platform/deploy/k3s/README.md#cloud-sign-in-and-companion-oauth) · [Supabase Data API permissions](https://supabase.com/docs/guides/api/securing-your-api)

## 4. Prepare the database connection for K3s

In the project's **Connect** panel, choose the direct PostgreSQL endpoint if reachable from the cluster, or the **session pooler** for IPv4 connectivity. Copy the host, port, database and username from the selected connection. The pooler username can include the project reference. Give the database user permission to connect, create the migration history and create or update application schema objects. [Supabase connection options](https://supabase.com/docs/guides/database/connecting-to-postgres)

Make an installation-specific copy of [cloud.example.yaml](../platform/deploy/k3s/cloud.example.yaml). Fill in `startup.issuer`, `startup.supabase-publishable-key`, and the `startup.postgres` connection fields. Keep TLS mode `verify-full` and use the endpoint hostname from **Connect**. When a CA file is needed, obtain the database CA, set `root-ca-file` to `/etc/loomspan/postgres/ca.crt`, and pass its Secret key name with `--postgres-ca-key`. Keep `password-file` pointing to `/etc/loomspan/postgres/password` and supply the password through the Secret selected by `--postgres-secret`.

Continue with the [K3s runbook](runbook-k3s.md) using that YAML, the database password, and the CA if required.

## Verify after Cloud starts

- Open the Cloud Site URL, request an email code, enter it and confirm that the signed-in application picker appears. An empty list is expected for a new user without applications.
- Connect an MCP companion to the public `/mcp` URL. Check the companion name on the consent screen, approve, and call `list_applications`. A successful call exercises the OAuth settings and the hook as well as Cloud authentication.
- If browser sign-in works but the companion receives 401, compare the SQL audience with the installed MCP URL and check that the hook is active. The [issuer verification procedure](../platform/deploy/k3s/README.md#cloud-sign-in-and-companion-oauth) also exercises token refresh.
