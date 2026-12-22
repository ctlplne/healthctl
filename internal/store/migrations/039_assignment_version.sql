-- The two roles on the day list share an optimistic concurrency check.
-- Existing visits get independent versions without changing either grant.
ALTER TABLE visits ADD COLUMN assignment_version uuid NOT NULL DEFAULT gen_random_uuid();

CREATE FUNCTION renew_visit_assignment() RETURNS trigger
LANGUAGE plpgsql SET search_path FROM CURRENT AS $$
BEGIN
 NEW.assignment_version := gen_random_uuid();
 RETURN NEW;
END $$;

-- Include automatic removal, identity suspension and department resets,
-- even when the assignment later returns to the same person.
CREATE TRIGGER visit_assignment_version BEFORE UPDATE OF clinician_id,observer_id,patient_id ON visits
 FOR EACH ROW EXECUTE FUNCTION renew_visit_assignment();
