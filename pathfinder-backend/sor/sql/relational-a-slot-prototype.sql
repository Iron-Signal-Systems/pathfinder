-- Additive slot candidate. Run with psql -X -1 -v ON_ERROR_STOP=1.
-- Default mode is empty disposable CI only. Populated upgrade requires
-- explicit authorization, exact database OID and retained contract.
SET LOCAL search_path=pg_catalog,pg_temp;
SET LOCAL lock_timeout='5s';
\if :{?PF_SLOT_UPGRADE}
 SELECT set_config('pathfinder.slot_upgrade', :'PF_SLOT_UPGRADE',true),
 set_config('pathfinder.slot_expected_oid', :'PF_SLOT_DB_OID',true),
 set_config('pathfinder.slot_expected_contract', :'PF_SLOT_CONTRACT',true);
\else
 SELECT set_config('pathfinder.slot_upgrade','fixture',true);
\endif
DO $guard$
DECLARE mode text:=current_setting('pathfinder.slot_upgrade');
BEGIN
 IF current_database()<>'pathfinder_c1_clone' OR current_user<>'postgres'
 OR current_setting('server_version_num')::integer NOT BETWEEN 180000 AND 189999
 OR to_regnamespace('pathfinder_slot_lab') IS NOT NULL
 OR EXISTS(SELECT 1 FROM pg_namespace WHERE nspname ~ '^pathfinder_slot_lab_')
 THEN RAISE EXCEPTION 'slot schema or database identity mismatch'; END IF;
 IF mode='fixture' THEN
  IF EXISTS(SELECT 1 FROM pathfinder.sensor_batch) THEN RAISE EXCEPTION 'empty disposable slot fixture required'; END IF;
 ELSIF mode='I_APPROVE_ADDITIVE_PATHFINDER_SLOTS' THEN
  IF (SELECT oid::text FROM pg_database WHERE datname=current_database())<>current_setting('pathfinder.slot_expected_oid')
  OR pathfinder_c_retained.retained_contract()<>current_setting('pathfinder.slot_expected_contract')
  OR EXISTS(SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND pid<>pg_backend_pid() AND backend_type='client backend')
  THEN RAISE EXCEPTION 'slot upgrade identity or quiescence mismatch'; END IF;
 ELSE RAISE EXCEPTION 'explicit slot upgrade authorization required'; END IF;
 IF (SELECT count(*) FROM pg_roles WHERE rolname IN('pf_retained_a','pf_retained_b','pf_retained_c','pf_retained_reclaim','pf_retained_reclaim_executor') AND NOT (rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls))<>5
 OR NOT EXISTS(SELECT 1 FROM pg_constraint WHERE conrelid='pathfinder.sensor_batch'::regclass AND conname='sensor_batch_retained_wire_check' AND convalidated)
 OR NOT EXISTS(SELECT 1 FROM pg_trigger WHERE tgrelid='pathfinder.sensor_batch'::regclass AND tgname='sensor_batch_retention_admission' AND tgenabled IN('O','A'))
 THEN RAISE EXCEPTION 'slot upgrade requires current retained schema and restricted roles'; END IF;
END $guard$;
-- Exclude concurrent admissions and retained completion changes during
-- DDL. Existing rows and their original identities remain untouched.
LOCK TABLE pathfinder.sensor_batch,pathfinder_a_stage.batch_completion,pathfinder_c_retained.batch_completion IN SHARE ROW EXCLUSIVE MODE;
CREATE SCHEMA pathfinder_slot_lab;
REVOKE ALL ON SCHEMA pathfinder_slot_lab FROM PUBLIC;
CREATE TABLE pathfinder_slot_lab.roster (
 table_name text PRIMARY KEY,
 parent_stream text UNIQUE
);
INSERT INTO pathfinder_slot_lab.roster(table_name,parent_stream)
SELECT c.relname,CASE c.relname
 WHEN 'sensor_observation' THEN 'observations'
 WHEN 'sensor_conntrack_event' THEN 'conntrack'
 WHEN 'sensor_identity_snapshot' THEN 'identity'
 WHEN 'sensor_health' THEN 'health'
 WHEN 'sensor_wifi_observation' THEN 'wifi'
 WHEN 'sensor_bt_classic_observation' THEN 'bluetooth_classic'
 WHEN 'sensor_ble_observation' THEN 'bluetooth_le' END
FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
WHERE n.nspname='pathfinder_a_stage' AND c.relkind='r'
AND c.relname<>'batch_completion';
DO $guard$ BEGIN
 IF (SELECT count(*) FROM pathfinder_slot_lab.roster)<>55
 OR (SELECT count(parent_stream) FROM pathfinder_slot_lab.roster)<>7
 THEN RAISE EXCEPTION 'unexpected staging roster'; END IF;
END $guard$;
CREATE TABLE pathfinder_slot_lab.slot (
 id integer PRIMARY KEY CHECK(id BETWEEN 1 AND 32),
 enabled boolean NOT NULL DEFAULT true,
 generation bigint NOT NULL DEFAULT 1 CHECK(generation>0),
 state text NOT NULL DEFAULT 'free' CHECK(state IN('free','open','sealed')),
 source_records bigint NOT NULL DEFAULT 0 CHECK(source_records>=0),
 source_bytes bigint NOT NULL DEFAULT 0 CHECK(source_bytes>=0),
 opened_at timestamptz
);
CREATE TABLE pathfinder_slot_lab.member (
 batch_id uuid PRIMARY KEY REFERENCES pathfinder.sensor_batch(batch_id),
 slot_id integer NOT NULL REFERENCES pathfinder_slot_lab.slot(id),
 generation bigint NOT NULL CHECK(generation>0),
 source_records bigint NOT NULL CHECK(source_records>0),
 source_bytes bigint NOT NULL CHECK(source_bytes>0),
 receipt_proof text NOT NULL CHECK(receipt_proof ~ '^[0-9a-f]{64}$'),
 native boolean NOT NULL DEFAULT false,
 authorized_at timestamptz,
 reclaimed_at timestamptz,
 CHECK(reclaimed_at IS NULL OR authorized_at IS NOT NULL)
);
CREATE INDEX slot_member_generation ON pathfinder_slot_lab.member(slot_id,generation);
CREATE INDEX slot_member_pending_authorization ON pathfinder_slot_lab.member(batch_id) WHERE native AND authorized_at IS NULL AND reclaimed_at IS NULL;
-- Provision only under the lab administrator, never from evidence input.
CREATE FUNCTION pathfinder_slot_lab.provision(p_id integer) RETURNS void
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $f$
DECLARE ns text; r record; k record; def text; body text; signature text; fn text; helper text;
BEGIN
 IF p_id IS NULL OR p_id NOT BETWEEN 1 AND 32 THEN RAISE EXCEPTION 'invalid slot id'; END IF;
 ns:='pathfinder_slot_lab_'||p_id;
 INSERT INTO pathfinder_slot_lab.slot(id) VALUES(p_id);
 EXECUTE format('CREATE SCHEMA %I',ns);
 EXECUTE format('REVOKE ALL ON SCHEMA %I FROM PUBLIC',ns);
 FOR r IN SELECT table_name FROM pathfinder_slot_lab.roster ORDER BY table_name LOOP
  EXECUTE format('CREATE TABLE %I.%I (LIKE pathfinder_a_stage.%I INCLUDING ALL)',ns,r.table_name,r.table_name);
 END LOOP;
 -- LIKE does not copy FKs. Rebind every internal edge after all targets
 -- exist, including the recursive DHCPv6 cycle. External batch FK stays.
 FOR k IN SELECT c.conname,c.confrelid,src.relname AS source_name,dst.relname AS target_name,
                 dn.nspname AS target_schema,pg_get_constraintdef(c.oid) AS ddl
 FROM pg_constraint c JOIN pg_class src ON src.oid=c.conrelid
 JOIN pg_namespace sn ON sn.oid=src.relnamespace
 JOIN pathfinder_slot_lab.roster roster_entry ON roster_entry.table_name=src.relname
 JOIN pg_class dst ON dst.oid=c.confrelid JOIN pg_namespace dn ON dn.oid=dst.relnamespace
 WHERE sn.nspname='pathfinder_a_stage' AND c.contype='f'
 LOOP
  def:=k.ddl;
  IF k.target_schema='pathfinder_a_stage' AND EXISTS(SELECT 1 FROM pathfinder_slot_lab.roster WHERE table_name=k.target_name) THEN
   def:=replace(def,format('REFERENCES pathfinder_a_stage.%I(',k.target_name),format('REFERENCES %I.%I(',ns,k.target_name));
   IF def=k.ddl THEN RAISE EXCEPTION 'FK rebind failed: %',k.conname; END IF;
  ELSIF k.confrelid<>'pathfinder.sensor_batch'::regclass THEN
   RAISE EXCEPTION 'unexpected external FK %',k.conname;
  END IF;
  EXECUTE format('ALTER TABLE %I.%I ADD CONSTRAINT %I %s',ns,k.source_name,k.conname,def);
 END LOOP;
 -- CI-only specialization; only A source and wireless helper routes change.
 FOREACH signature IN ARRAY ARRAY['merge_sensor_wifi(uuid,date[])',
  'merge_sensor_bt_classic(uuid,date[])','merge_sensor_ble(uuid,date[])',
  'commit_v7(uuid,text)','commit_individual(uuid,text)','commit_wireless(uuid,text)']
 LOOP
  fn:=split_part(signature,'(',1);
  body:=pg_get_functiondef(('pathfinder_c_retained.'||signature)::regprocedure);
  body:=replace(body,'pathfinder_c_retained.'||fn||'(',format('%I.%I(',ns,fn));
  body:=replace(body,'pathfinder_a_stage.batch_completion','__pf_shared_a_completion__');
  body:=replace(body,'pathfinder_a_stage.',format('%I.',ns));
  body:=replace(body,'__pf_shared_a_completion__','pathfinder_a_stage.batch_completion');
  FOREACH helper IN ARRAY ARRAY['merge_sensor_wifi','merge_sensor_bt_classic','merge_sensor_ble'] LOOP
   body:=replace(body,'pathfinder_c_retained.'||helper||'(',format('%I.%I(',ns,helper));
  END LOOP;
  EXECUTE body;
  EXECUTE format('REVOKE ALL ON FUNCTION %I.%s FROM PUBLIC',ns,signature);
  EXECUTE format('GRANT EXECUTE ON FUNCTION %I.%s TO pf_retained_c',ns,signature);
 END LOOP;
 -- Runtime roles cannot create or own any slot object. The existing
 -- NOLOGIN executor alone can truncate the fixed FK island.
 EXECUTE format('GRANT USAGE ON SCHEMA %I TO pf_retained_a,pf_retained_b,pf_retained_c,pf_retained_reclaim_executor',ns);
 EXECUTE format('GRANT SELECT,INSERT ON ALL TABLES IN SCHEMA %I TO pf_retained_a',ns);
 EXECUTE format('GRANT SELECT ON ALL TABLES IN SCHEMA %I TO pf_retained_b,pf_retained_c',ns);
 EXECUTE format('GRANT SELECT,TRUNCATE ON ALL TABLES IN SCHEMA %I TO pf_retained_reclaim_executor',ns);
END $f$;
-- Caller owns this transaction through COPY and ledger commit. One
-- allocator locks the slot row; no split original and no over-capacity.
CREATE FUNCTION pathfinder_slot_lab.reserve(p_batch uuid,p_pin text,p_target bigint,p_native boolean DEFAULT false,p_byte_target bigint DEFAULT 1073741824)
RETURNS TABLE(slot_id integer,generation bigint)
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $f$
DECLARE b pathfinder.sensor_batch%ROWTYPE; s pathfinder_slot_lab.slot%ROWTYPE;
BEGIN
 IF p_target IS NULL OR p_target<1 OR p_native IS NULL OR p_byte_target IS NULL OR p_byte_target<1 THEN RAISE EXCEPTION 'invalid slot target'; END IF;
 SELECT * INTO STRICT b FROM pathfinder.sensor_batch WHERE batch_id=p_batch;
 IF b.record_count>p_target OR b.payload_bytes>p_byte_target THEN RAISE EXCEPTION 'original exceeds prototype slot limit'; END IF;
 SELECT * INTO s FROM pathfinder_slot_lab.slot x
 WHERE x.enabled AND x.state IN('open','free') AND x.source_records<=p_target-b.record_count
 AND x.source_bytes<=p_byte_target-b.payload_bytes
 ORDER BY (x.state='open') DESC,x.id LIMIT 1 FOR UPDATE SKIP LOCKED;
 IF NOT FOUND THEN RETURN; END IF;
 INSERT INTO pathfinder_slot_lab.member(batch_id,slot_id,generation,source_records,source_bytes,receipt_proof,native)
 VALUES(b.batch_id,s.id,s.generation,b.record_count,b.payload_bytes,p_pin,p_native);
 UPDATE pathfinder_slot_lab.slot x SET state='open',source_records=x.source_records+b.record_count,source_bytes=x.source_bytes+b.payload_bytes,
 opened_at=coalesce(x.opened_at,clock_timestamp()) WHERE x.id=s.id;
 RETURN QUERY SELECT s.id,s.generation;
END $f$;
-- The only reservation authority callable by A. A holds the original
-- transaction lock throughout registration, reservation and completion.
-- Replay is a read-only ledger assertion, never a new allocation. The
-- executor reads the membership on A's behalf without granting A access.
CREATE FUNCTION pathfinder_slot_lab.reserve_native(p_batch uuid,p_pin text,p_target bigint,p_replay boolean)
RETURNS TABLE(slot_id integer,generation bigint)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $f$
BEGIN
 IF p_target IS NULL OR p_target NOT BETWEEN 1 AND 1000000 OR p_replay IS NULL THEN RAISE EXCEPTION 'invalid native slot request'; END IF;
 IF p_replay THEN
  -- One snapshot sees both release checkpoints or neither. A released
  -- member is an immutable receipt; its physical slot may be reused.
  RETURN QUERY SELECT m.slot_id,m.generation
  FROM pathfinder_slot_lab.member m
  JOIN pathfinder_a_stage.batch_completion a ON a.batch_id=m.batch_id
  JOIN pathfinder.sensor_batch b ON b.batch_id=m.batch_id
  JOIN pathfinder_slot_lab.slot s ON s.id=m.slot_id
  WHERE m.batch_id=p_batch AND m.native
  AND m.receipt_proof=p_pin AND a.receipt_proof=p_pin
  AND m.source_records=a.source_records AND m.source_records=b.record_count
  AND m.source_bytes=b.payload_bytes
  AND m.reclaimed_at IS NOT DISTINCT FROM a.reclaimed_at
  AND ((m.reclaimed_at IS NULL AND s.generation=m.generation AND s.state IN('open','sealed'))
       OR (m.reclaimed_at IS NOT NULL AND s.generation>m.generation));
  IF NOT FOUND THEN RAISE EXCEPTION 'native A replay membership mismatch'; END IF;
  RETURN;
 END IF;
 -- A caller cannot request allocation for an already committed original,
 -- even if its membership is absent. New allocations retain the bounds.
 IF EXISTS(SELECT 1 FROM pathfinder_a_stage.batch_completion WHERE batch_id=p_batch)
 THEN RAISE EXCEPTION 'native A allocation requires uncommitted original'; END IF;
 RETURN QUERY SELECT * FROM pathfinder_slot_lab.reserve(p_batch,p_pin,p_target,true,1073741824);
END $f$;
CREATE FUNCTION pathfinder_slot_lab.seal(p_id integer,p_gen bigint) RETURNS void
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $f$
BEGIN
 UPDATE pathfinder_slot_lab.slot SET state='sealed'
 WHERE id=p_id AND generation=p_gen AND state='open' AND source_records>0;
 IF NOT FOUND THEN RAISE EXCEPTION 'slot cannot be sealed'; END IF;
END $f$;
-- Lab-only authorization. This validates the real durable C ledger;
-- production must ALSO read the actual independent B/C proof files and
-- match wireless report conservation before invoking the final gate.
CREATE FUNCTION pathfinder_slot_lab.authorize(p_batch uuid,p_id integer,p_gen bigint,p_pin text) RETURNS void
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $f$
BEGIN
 PERFORM 1 FROM pathfinder_slot_lab.slot WHERE id=p_id AND generation=p_gen AND state IN('open','sealed') FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'stale slot authorization'; END IF;
 UPDATE pathfinder_slot_lab.member m SET authorized_at=coalesce(m.authorized_at,clock_timestamp())
 FROM pathfinder_c_retained.batch_completion c,pathfinder.sensor_batch b
 WHERE m.batch_id=p_batch AND m.slot_id=p_id AND m.generation=p_gen AND m.reclaimed_at IS NULL
 AND c.batch_id=m.batch_id AND b.batch_id=m.batch_id
 AND m.receipt_proof=p_pin AND c.receipt_proof=p_pin
 AND c.contract_sha256=pathfinder_c_retained.retained_contract()
 AND b.record_count=m.source_records AND c.source_records=m.source_records
 AND c.summarized_records+c.individual_records+c.expired_records=m.source_records;
 IF NOT FOUND THEN RAISE EXCEPTION 'incomplete or mismatched C coverage'; END IF;
END $f$;
-- No CASCADE; all 55 tables named explicitly from the fixed roster.
-- Verify exact parent counts for every member and no unowned parents.
-- Truncate and ledger/generation updates are one transaction.
CREATE FUNCTION pathfinder_slot_lab.reclaim(p_id integer,p_gen bigint) RETURNS bigint
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $f$
DECLARE s pathfinder_slot_lab.slot%ROWTYPE; r record; ns text; tbls text; bad boolean; expected bigint; expected_bytes bigint; native_count bigint; updated_count bigint; released_at timestamptz;
BEGIN
 PERFORM pg_advisory_xact_lock(731942,p_id);
 SELECT * INTO STRICT s FROM pathfinder_slot_lab.slot WHERE id=p_id FOR UPDATE;
 IF s.state<>'sealed' OR s.generation<>p_gen THEN RAISE EXCEPTION 'stale or unsealed slot'; END IF;
 IF NOT EXISTS(SELECT 1 FROM pathfinder_slot_lab.member WHERE slot_id=p_id AND generation=p_gen)
 OR EXISTS(SELECT 1 FROM pathfinder_slot_lab.member WHERE slot_id=p_id AND generation=p_gen AND (authorized_at IS NULL OR reclaimed_at IS NOT NULL))
 THEN RAISE EXCEPTION 'slot contains unfinished members'; END IF;
 SELECT sum(source_records),sum(source_bytes) INTO expected,expected_bytes FROM pathfinder_slot_lab.member WHERE slot_id=p_id AND generation=p_gen;
 IF expected<>s.source_records OR expected_bytes<>s.source_bytes THEN RAISE EXCEPTION 'slot ledger count mismatch'; END IF;
 ns:='pathfinder_slot_lab_'||p_id;
 SELECT string_agg(format('%I.%I',ns,table_name),',' ORDER BY table_name) INTO tbls FROM pathfinder_slot_lab.roster;
 -- Prevent concurrent readers/writers during the final gate. The future
 -- runtime must acquire a generation lease before accessing slot tables.
 EXECUTE 'LOCK TABLE '||tbls||' IN ACCESS EXCLUSIVE MODE';
 FOR r IN SELECT * FROM pathfinder_slot_lab.roster WHERE parent_stream IS NOT NULL LOOP
  EXECUTE format('WITH actual AS (SELECT batch_id,count(*) n FROM %I.%I GROUP BY batch_id),
    expected AS (SELECT m.batch_id,m.source_records n FROM pathfinder_slot_lab.member m JOIN pathfinder.sensor_batch b USING(batch_id)
    WHERE m.slot_id=$1 AND m.generation=$2 AND b.stream=$3)
    SELECT EXISTS(SELECT 1 FROM actual FULL JOIN expected USING(batch_id) WHERE actual.n IS DISTINCT FROM expected.n)',ns,r.table_name)
  INTO bad USING p_id,p_gen,r.parent_stream;
  IF bad THEN RAISE EXCEPTION 'slot parent count mismatch: %',r.table_name; END IF;
 END LOOP;
 -- Native originals must also retire their shared A completion pin.
 -- Mirrored/synthetic fixtures never claim the shared A rows are gone.
 -- The exact receipt pin and count are checked again before release.
 SELECT count(*) INTO native_count FROM pathfinder_slot_lab.member m
 WHERE m.slot_id=p_id AND m.generation=p_gen AND m.native;
 IF EXISTS(
 SELECT 1 FROM pathfinder_slot_lab.member m
 LEFT JOIN pathfinder_a_stage.batch_completion a ON a.batch_id=m.batch_id
 WHERE m.slot_id=p_id AND m.generation=p_gen AND m.native
 AND (a.batch_id IS NULL OR a.receipt_proof IS DISTINCT FROM m.receipt_proof
 OR a.source_records IS DISTINCT FROM m.source_records OR a.reclaimed_at IS NOT NULL))
 THEN RAISE EXCEPTION 'native A completion mismatch'; END IF;
 -- No native batch may simultaneously have a shared staging parent.
 -- Both storage paths use the same batch identity and completion pin.
 FOR r IN SELECT * FROM pathfinder_slot_lab.roster WHERE parent_stream IS NOT NULL LOOP
  EXECUTE format('SELECT EXISTS(SELECT 1 FROM pathfinder_a_stage.%I a JOIN pathfinder_slot_lab.member m USING(batch_id) WHERE m.slot_id=$1 AND m.generation=$2 AND m.native)',r.table_name)
  INTO bad USING p_id,p_gen;
  IF bad THEN RAISE EXCEPTION 'native original also present in shared A: %',r.table_name; END IF;
 END LOOP;
 EXECUTE 'TRUNCATE TABLE '||tbls||' RESTRICT';
 released_at:=clock_timestamp();
 UPDATE pathfinder_a_stage.batch_completion a SET reclaimed_at=released_at
 FROM pathfinder_slot_lab.member m
 WHERE m.slot_id=p_id AND m.generation=p_gen AND m.native AND a.batch_id=m.batch_id
 AND a.receipt_proof=m.receipt_proof AND a.source_records=m.source_records AND a.reclaimed_at IS NULL;
 GET DIAGNOSTICS updated_count=ROW_COUNT;
 IF updated_count<>native_count THEN RAISE EXCEPTION 'native A checkpoint count mismatch'; END IF;
 UPDATE pathfinder_slot_lab.member SET reclaimed_at=released_at WHERE slot_id=p_id AND generation=p_gen;
 UPDATE pathfinder_slot_lab.slot SET generation=generation+1,state='free',source_records=0,source_bytes=0,opened_at=NULL WHERE id=p_id;
 RETURN expected;
END $f$;
-- Lab manager, not invoked by A's COPY transaction. Serialize physical
-- DDL, seal only currently available rows, and grow at most one slot per
-- pass. No shrink/drop of physical tables. Source bytes are admission
-- accounting, not measured PostgreSQL heap/index/WAL consumption.
CREATE FUNCTION pathfinder_slot_lab.manage(p_max integer,p_records bigint,p_bytes bigint,p_age interval,p_wait_records bigint DEFAULT 0,p_wait_bytes bigint DEFAULT 0)
RETURNS TABLE(sealed integer,provisioned integer,blocked boolean)
LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $f$
DECLARE n integer; next_id integer; done integer;
BEGIN
 IF p_max IS NULL OR p_max NOT BETWEEN 8 AND 32 OR p_records IS NULL OR p_records<1
 OR p_bytes IS NULL OR p_bytes<1 OR p_age IS NULL OR p_age<=interval '0 seconds'
 OR p_wait_records IS NULL OR p_wait_records<0 OR p_wait_bytes IS NULL OR p_wait_bytes<0
 OR (p_wait_records=0)<>(p_wait_bytes=0)
 THEN RAISE EXCEPTION 'invalid slot management policy'; END IF;
 IF p_wait_records>p_records OR p_wait_bytes>p_bytes THEN RAISE EXCEPTION 'waiting original exceeds slot policy'; END IF;
 sealed:=0;provisioned:=0;blocked:=false;
 IF NOT pg_try_advisory_xact_lock(731943,0) THEN blocked:=true;RETURN NEXT;RETURN; END IF;
 -- Avoid waiting behind an active A writer. A sealed generation is
 -- immutable; C/B may still complete its committed originals.
 WITH due AS (
 SELECT id FROM pathfinder_slot_lab.slot
 WHERE state='open' AND (source_records>=p_records OR source_bytes>=p_bytes
 OR opened_at<=clock_timestamp()-p_age
 OR (p_wait_records>0 AND (source_records>p_records-p_wait_records OR source_bytes>p_bytes-p_wait_bytes)))
 ORDER BY id FOR UPDATE SKIP LOCKED
 )
 UPDATE pathfinder_slot_lab.slot s SET state='sealed' FROM due WHERE s.id=due.id;
 GET DIAGNOSTICS done=ROW_COUNT;sealed:=done;
 IF p_wait_records>0 THEN
  IF EXISTS(SELECT 1 FROM pathfinder_slot_lab.slot WHERE state IN('free','open')
  AND source_records<=p_records-p_wait_records AND source_bytes<=p_bytes-p_wait_bytes)
  THEN RETURN NEXT;RETURN; END IF;
  SELECT count(*) INTO n FROM pathfinder_slot_lab.slot;
  IF n<p_max THEN
   SELECT min(i) INTO next_id FROM generate_series(1,p_max) i
   WHERE NOT EXISTS(SELECT 1 FROM pathfinder_slot_lab.slot WHERE id=i);
   IF next_id IS NULL THEN RAISE EXCEPTION 'slot provision roster mismatch'; END IF;
   PERFORM pathfinder_slot_lab.provision(next_id);provisioned:=1;
  ELSE blocked:=true; END IF;
 END IF;
 RETURN NEXT;
END $f$;
-- Service-safe manager. DDL remains offline/admin-only. An administrator
-- may provision additional empty slots and disable them before startup.
-- Runtime activation changes only one existing empty slot's enabled bit.
CREATE FUNCTION pathfinder_slot_lab.manage_native(p_wait_records bigint,p_wait_bytes bigint)
RETURNS TABLE(sealed integer,activated integer,blocked boolean)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $f$
DECLARE next_id integer; done integer;
BEGIN
 IF p_wait_records IS NULL OR p_wait_records NOT BETWEEN 0 AND 1000000
 OR p_wait_bytes IS NULL OR p_wait_bytes NOT BETWEEN 0 AND 1073741824
 OR (p_wait_records=0)<>(p_wait_bytes=0) THEN RAISE EXCEPTION 'invalid native slot pressure'; END IF;
 sealed:=0;activated:=0;blocked:=false;
 IF NOT pg_try_advisory_xact_lock(731943,0) THEN blocked:=true;RETURN NEXT;RETURN;END IF;
 WITH due AS (
 SELECT id FROM pathfinder_slot_lab.slot
 WHERE enabled AND state='open' AND (source_records>=1000000 OR source_bytes>=1073741824
 OR opened_at<=clock_timestamp()-interval '30 seconds'
 OR (p_wait_records>0 AND (source_records>1000000-p_wait_records OR source_bytes>1073741824-p_wait_bytes)))
 ORDER BY id FOR UPDATE SKIP LOCKED
 )
 UPDATE pathfinder_slot_lab.slot s SET state='sealed' FROM due WHERE s.id=due.id;
 GET DIAGNOSTICS done=ROW_COUNT;sealed:=done;
 IF p_wait_records>0 THEN
  -- A writer may have temporarily locked a fitting slot. Do not
  -- activate more capacity merely because of transient lock contention.
  IF EXISTS(SELECT 1 FROM pathfinder_slot_lab.slot WHERE enabled AND state IN('free','open')
   AND source_records<=1000000-p_wait_records AND source_bytes<=1073741824-p_wait_bytes)
  THEN RETURN NEXT;RETURN;END IF;
  SELECT id INTO next_id FROM pathfinder_slot_lab.slot
   WHERE NOT enabled AND state='free' AND source_records=0 AND source_bytes=0
   ORDER BY id LIMIT 1 FOR UPDATE SKIP LOCKED;
  IF FOUND THEN
   UPDATE pathfinder_slot_lab.slot SET enabled=true WHERE id=next_id;activated:=1;
  ELSE blocked:=true;END IF;
 END IF;
 RETURN NEXT;
END $f$;
REVOKE ALL ON ALL FUNCTIONS IN SCHEMA pathfinder_slot_lab FROM PUBLIC;
REVOKE ALL ON ALL TABLES IN SCHEMA pathfinder_slot_lab FROM PUBLIC;
GRANT USAGE ON SCHEMA pathfinder_slot_lab TO pf_retained_a,pf_retained_b,pf_retained_c,pf_retained_reclaim,pf_retained_reclaim_executor;
GRANT SELECT ON pathfinder_slot_lab.slot,pathfinder_slot_lab.member TO pf_retained_b,pf_retained_c,pf_retained_reclaim;
GRANT SELECT ON pathfinder_slot_lab.roster TO pf_retained_reclaim_executor;
GRANT SELECT,UPDATE ON pathfinder_slot_lab.slot TO pf_retained_reclaim_executor;
GRANT SELECT,INSERT,UPDATE ON pathfinder_slot_lab.member TO pf_retained_reclaim_executor;
GRANT EXECUTE ON FUNCTION pathfinder_slot_lab.reserve(uuid,text,bigint,boolean,bigint) TO pf_retained_reclaim_executor;
-- Transfer only the four checked operations. The provision/manage
-- functions remain administrator-only; no login can invoke dynamic DDL.
GRANT CREATE ON SCHEMA pathfinder_slot_lab TO pf_retained_reclaim_executor;
ALTER FUNCTION pathfinder_slot_lab.reserve_native(uuid,text,bigint,boolean) OWNER TO pf_retained_reclaim_executor;
ALTER FUNCTION pathfinder_slot_lab.authorize(uuid,integer,bigint,text) OWNER TO pf_retained_reclaim_executor;
ALTER FUNCTION pathfinder_slot_lab.reclaim(integer,bigint) OWNER TO pf_retained_reclaim_executor;
ALTER FUNCTION pathfinder_slot_lab.manage_native(bigint,bigint) OWNER TO pf_retained_reclaim_executor;
REVOKE CREATE ON SCHEMA pathfinder_slot_lab FROM pf_retained_reclaim_executor;
ALTER FUNCTION pathfinder_slot_lab.authorize(uuid,integer,bigint,text) SECURITY DEFINER;
ALTER FUNCTION pathfinder_slot_lab.reclaim(integer,bigint) SECURITY DEFINER;
GRANT EXECUTE ON FUNCTION pathfinder_slot_lab.reserve_native(uuid,text,bigint,boolean) TO pf_retained_a;
GRANT EXECUTE ON FUNCTION pathfinder_slot_lab.manage_native(bigint,bigint) TO pf_retained_a,pf_retained_reclaim;
GRANT EXECUTE ON FUNCTION pathfinder_slot_lab.authorize(uuid,integer,bigint,text),pathfinder_slot_lab.reclaim(integer,bigint) TO pf_retained_reclaim;
-- Lab-only defense in depth: legacy SQL must reject pending native rows
-- even if invoked without the Go scheduler's discovery filter.
GRANT USAGE ON SCHEMA pathfinder_slot_lab TO pf_retained_reclaim_executor;
GRANT SELECT ON pathfinder_slot_lab.member TO pf_retained_reclaim_executor;
DO $guard_legacy$
DECLARE ddl text; anchor text:=' IF a.reclaimed_at IS NOT NULL THEN RETURN QUERY SELECT 0::bigint,true; RETURN; END IF;';
BEGIN
 ddl:=pg_get_functiondef('pathfinder_a_stage.reclaim_committed(uuid,text,text,bigint,bigint,bigint,bigint,bigint,bigint)'::regprocedure);
 IF strpos(ddl,anchor)=0 THEN RAISE EXCEPTION 'legacy reclaim function drift'; END IF;
 ddl:=replace(ddl,anchor,anchor||E'\n IF EXISTS(SELECT 1 FROM pathfinder_slot_lab.member WHERE batch_id=p_batch AND native AND reclaimed_at IS NULL) THEN RAISE EXCEPTION ''slot-owned original requires slot reclamation''; END IF;');
 EXECUTE ddl;
END $guard_legacy$;
-- Eight active slots; populated upgrades also provision eight standby
-- slots. More may be provisioned offline up to 32 after catalog/storage
-- measurements. Never perform physical DDL in a running worker.
SELECT pathfinder_slot_lab.provision(i) FROM generate_series(1,8) i;
DO $standby$ BEGIN
 IF current_setting('pathfinder.slot_upgrade')='I_APPROVE_ADDITIVE_PATHFINDER_SLOTS' THEN
  PERFORM pathfinder_slot_lab.provision(i) FROM generate_series(9,16) i;
  UPDATE pathfinder_slot_lab.slot SET enabled=false WHERE id>8;
 END IF;
END $standby$;
SELECT 'PATHFINDER_ADDITIVE_SLOT_SCHEMA_PASS' AS result;
