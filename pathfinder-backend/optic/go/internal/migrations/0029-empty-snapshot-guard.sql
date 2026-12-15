-- 0029: an empty provider snapshot cannot withdraw existing intelligence.
BEGIN;
LOCK TABLE optic_runtime.schema_revision IN ACCESS EXCLUSIVE MODE;
DO $guard$
BEGIN
 IF current_database()<>'pathfinder_optic' OR (SELECT max(revision) FROM optic_runtime.schema_revision) IS DISTINCT FROM 28 THEN RAISE EXCEPTION 'requires OPTIC revision 28'; END IF;
 IF EXISTS(SELECT 1 FROM optic_runtime.acquisition_schedule WHERE active_attempt_id IS NOT NULL) OR EXISTS(SELECT 1 FROM optic_runtime.processing_dispatch WHERE terminal IS NULL) THEN RAISE EXCEPTION 'quiesce OPTIC before snapshot guard migration'; END IF;
END
$guard$;
-- Reconciliation already locks the collection before inserting its receipt.
-- P1301 is the existing collection-local proof rejection: the scheduler
-- rolls back the attempted reconciliation and records a durable block.
-- Initial empty snapshots may be recorded; they cannot remove membership.
CREATE FUNCTION optic_lifecycle.guard_empty_snapshot() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog AS $fn$
BEGIN
 IF NEW.member_count=0 THEN
  PERFORM 1 FROM optic_source.collection WHERE collection_id=NEW.collection_id FOR UPDATE;
  IF EXISTS(SELECT 1 FROM optic_lifecycle.snapshot_member WHERE collection_id=NEW.collection_id AND listed) THEN
   RAISE EXCEPTION 'empty snapshot cannot withdraw existing listed intelligence' USING ERRCODE='P1301';
  END IF;
 END IF;
 RETURN NEW;
END
$fn$;
REVOKE ALL ON FUNCTION optic_lifecycle.guard_empty_snapshot() FROM PUBLIC;
CREATE TRIGGER guard_empty_snapshot BEFORE INSERT ON optic_lifecycle.snapshot_receipt
 FOR EACH ROW EXECUTE FUNCTION optic_lifecycle.guard_empty_snapshot();
INSERT INTO optic_runtime.schema_revision(revision) VALUES(29);
COMMIT;
