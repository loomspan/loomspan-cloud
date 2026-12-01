-- Run in the dedicated Supabase issuer database as its project operator.
-- Replace the example URL with the exact installation origin followed by /mcp.
begin;

create schema if not exists loomspan_auth;
revoke all on schema loomspan_auth from public, anon, authenticated, service_role;
grant usage on schema loomspan_auth to supabase_auth_admin;

create or replace function loomspan_auth.custom_access_token_hook(event jsonb)
returns jsonb
language sql
stable
set search_path = ''
as $function$
  select case
    when nullif(event #>> '{claims,client_id}', '') is not null then
      pg_catalog.jsonb_set(event, '{claims,aud}', pg_catalog.to_jsonb('https://cloud.example.com/mcp'::text))
    else event
  end;
$function$;

revoke all on function loomspan_auth.custom_access_token_hook(jsonb)
  from public, anon, authenticated, service_role;
grant execute on function loomspan_auth.custom_access_token_hook(jsonb) to supabase_auth_admin;

create or replace function public.loomspan_pending_companion_name(requested_authorization_id text)
returns table(client_name text)
language sql
stable
security definer
set search_path = ''
as $function$
  select client.client_name
    from auth.oauth_authorizations as pending
    join auth.oauth_clients as client on client.id = pending.client_id
   where requested_authorization_id ~ '^[a-z2-7]{32}$'
     and pending.authorization_id = requested_authorization_id
     and pending.status = 'pending'
     and pending.expires_at > pg_catalog.statement_timestamp()
     and client.deleted_at is null;
$function$;

revoke all on function public.loomspan_pending_companion_name(text)
  from public, authenticated, service_role, supabase_auth_admin;
grant execute on function public.loomspan_pending_companion_name(text) to anon;

commit;
