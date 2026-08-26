-- name: GetFlavors :many
SELECT 
    id,
    flavorid,
    name,
    vcpus,
    memory_mb,
    root_gb,
    ephemeral_gb,
    swap,
    rxtx_factor,
    disabled,
    is_public
FROM flavors;

-- name: GetQuotas :many
SELECT 
    id,
    project_id,
    resource,
    hard_limit
FROM quotas;

-- name: GetAggregates :many
SELECT 
    id,
    uuid,
    name,
    created_at,
    updated_at
FROM aggregates;

-- name: GetAggregateHosts :many
SELECT 
    ah.id,
    ah.host,
    ah.aggregate_id,
    a.name as aggregate_name,
    a.uuid as aggregate_uuid
FROM aggregate_hosts ah
JOIN aggregates a ON ah.aggregate_id = a.id;

-- name: GetQuotaClassDefaults :many
SELECT 
    resource,
    hard_limit
FROM quota_classes
WHERE class_name = 'default';

-- name: GetQuotaUsages :many
SELECT 
    id,
    project_id,
    resource,
    in_use,
    reserved,
    until_refresh,
    user_id
FROM quota_usages;

-- name: GetGPUAggregates :many
SELECT
    a.id,
    a.name,
    GROUP_CONCAT(ah.host SEPARATOR ',') as hosts
FROM aggregates a
JOIN aggregate_metadata am ON am.aggregate_id = a.id 
JOIN aggregate_hosts ah ON ah.aggregate_id = a.id
WHERE am.key LIKE "%gpu%" AND am.value = "true"
GROUP BY a.id, a.name;

-- name: GetGPUFlavors :many
SELECT
    fes.value as gpu,
    f.flavorid,
    fes2.`key` as aggregate_spec,
    GROUP_CONCAT(DISTINCT ah.host ORDER BY ah.host SEPARATOR ', ') as hosts,
    f.name,
    f.id 
FROM
    flavor_extra_specs fes 
JOIN flavors f on f.id = fes.flavor_id
JOIN flavor_extra_specs fes2 on fes2.flavor_id = fes.flavor_id
JOIN aggregate_metadata am 
    ON am.`key` = REPLACE(fes2.`key`, "aggregate_instance_extra_specs:", "")
    AND am.value = fes2.value
JOIN aggregate_hosts ah 
    ON ah.aggregate_id = am.aggregate_id
WHERE fes.`key` = "pci_passthrough:alias" 
AND fes2.`key` LIKE "aggregate_instance_extra_specs%"
GROUP BY f.flavorid, fes.value, fes2.`key`;