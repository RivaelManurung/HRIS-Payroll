-- DYN-01: adding a rule version affects every company that shares the global tax and BPJS tables, so it has its own
-- permission, granted to Super Admin only.
INSERT INTO role_permissions (role_id, permission)
SELECT r.id, 'tax.rules.manage' FROM roles r WHERE r.name = 'Super Admin'
ON CONFLICT DO NOTHING;
