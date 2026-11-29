-- Work locations for the attendance geofence. Rows are deactivated, never deleted: attendance_events refer to them.
-- An employee with no assignment may clock in at any active location of the company.
CREATE TABLE IF NOT EXISTS work_locations (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    name VARCHAR(120) NOT NULL,
    latitude NUMERIC(9,6) NOT NULL CHECK (latitude BETWEEN -90 AND 90),
    longitude NUMERIC(9,6) NOT NULL CHECK (longitude BETWEEN -180 AND 180),
    radius_m INT NOT NULL CHECK (radius_m BETWEEN 10 AND 5000),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_work_locations_name ON work_locations(company_id, lower(name));
CREATE INDEX IF NOT EXISTS idx_work_locations_company_active ON work_locations(company_id) WHERE is_active;

CREATE TABLE IF NOT EXISTS employee_work_locations (
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    employee_external_id VARCHAR(100) NOT NULL,
    location_id UUID NOT NULL REFERENCES work_locations(id) ON DELETE RESTRICT,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (company_id, employee_external_id, location_id)
);
CREATE INDEX IF NOT EXISTS idx_employee_work_locations_location ON employee_work_locations(location_id);
