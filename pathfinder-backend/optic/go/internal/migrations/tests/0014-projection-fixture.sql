-- Disposable CI only. No publisher or production key is provisioned.
INSERT INTO optic_correlation.projection_binding(authority,scope,epoch,public_key,enabled,review_ref)
VALUES
 ('projection-fixture','ci-optic','00000000-0000-4000-8000-000000000010',decode('d75a980182b10ab7d54bfed3c964073a0ee172f3daa62325af021a68f707511a','hex'),true,'disposable integration fixture'),
 ('projection-disabled','ci-optic','00000000-0000-4000-8000-000000000010',decode('d75a980182b10ab7d54bfed3c964073a0ee172f3daa62325af021a68f707511a','hex'),false,'disposable disabled binding');
