-- +goose Up
-- The backend owns these tables. With no policies, even a client with DML
-- grants cannot access rows. Keep table and sequence grants restricted too.
ALTER TABLE cloud_owners ENABLE ROW LEVEL SECURITY;
ALTER TABLE cloud_applications ENABLE ROW LEVEL SECURITY;
ALTER TABLE cloud_staged_revisions ENABLE ROW LEVEL SECURITY;
ALTER TABLE cloud_publication_requests ENABLE ROW LEVEL SECURITY;
ALTER TABLE cloud_application_variables ENABLE ROW LEVEL SECURITY;
ALTER TABLE cloud_variable_key_check ENABLE ROW LEVEL SECURITY;
ALTER TABLE cloud_application_memberships ENABLE ROW LEVEL SECURITY;
ALTER TABLE cloud_application_skill_roles ENABLE ROW LEVEL SECURITY;
ALTER TABLE cloud_application_skill_role_grants ENABLE ROW LEVEL SECURITY;
ALTER TABLE cloud_application_integrations ENABLE ROW LEVEL SECURITY;
ALTER TABLE cloud_application_integration_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE cloud_application_writers ENABLE ROW LEVEL SECURITY;
ALTER TABLE cloud_engine_exits ENABLE ROW LEVEL SECURITY;

-- +goose Down
ALTER TABLE cloud_engine_exits DISABLE ROW LEVEL SECURITY;
ALTER TABLE cloud_application_writers DISABLE ROW LEVEL SECURITY;
ALTER TABLE cloud_application_integration_keys DISABLE ROW LEVEL SECURITY;
ALTER TABLE cloud_application_integrations DISABLE ROW LEVEL SECURITY;
ALTER TABLE cloud_application_skill_role_grants DISABLE ROW LEVEL SECURITY;
ALTER TABLE cloud_application_skill_roles DISABLE ROW LEVEL SECURITY;
ALTER TABLE cloud_application_memberships DISABLE ROW LEVEL SECURITY;
ALTER TABLE cloud_variable_key_check DISABLE ROW LEVEL SECURITY;
ALTER TABLE cloud_application_variables DISABLE ROW LEVEL SECURITY;
ALTER TABLE cloud_publication_requests DISABLE ROW LEVEL SECURITY;
ALTER TABLE cloud_staged_revisions DISABLE ROW LEVEL SECURITY;
ALTER TABLE cloud_applications DISABLE ROW LEVEL SECURITY;
ALTER TABLE cloud_owners DISABLE ROW LEVEL SECURITY;
