-- Disposable lab extension; applied after prior receiver/restore fixtures.
BEGIN;
-- The worker cannot claim successful completion merely by reporting true.
-- Match the immutable receipt to the operation before invoking the existing
-- gate- and lease-fenced completion. No external signature is implied.
CREATE FUNCTION nx_platform_tx_lab.finish_receipted_notice(p_id uuid,p_attempt integer,p_token uuid,p_receipt uuid)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 IF p_receipt IS NULL OR NOT EXISTS(
  SELECT 1 FROM nx_platform_tx_lab.receipt r
  JOIN nx_platform_tx_lab.operation o USING(operation_id)
  WHERE r.operation_id=p_id AND r.receipt_id=p_receipt AND r.payload=o.notice
 ) THEN RETURN false; END IF;
 RETURN nx_platform_tx_lab.finish_notice(p_id,p_attempt,p_token,true);
END
$$;
REVOKE ALL ON FUNCTION nx_platform_tx_lab.finish_receipted_notice(uuid,integer,uuid,uuid) FROM PUBLIC;
REVOKE ALL ON FUNCTION nx_platform_tx_lab.finish_notice(uuid,integer,uuid,boolean) FROM nx_platform_delivery_lab;
GRANT EXECUTE ON FUNCTION nx_platform_tx_lab.finish_receipted_notice(uuid,integer,uuid,uuid) TO nx_platform_delivery_lab;
COMMIT;
