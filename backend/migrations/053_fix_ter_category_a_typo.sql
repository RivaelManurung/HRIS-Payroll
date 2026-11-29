-- FIN-02: category A tier "8900001-103000000 @ 24%" lost a digit in 002_seed_data.sql. The neighbouring tiers
-- (77,500,001-89,000,000 @ 23% and 103,000,001-125,000,000 @ 25%) make the intended start 89,000,001 unambiguous.
-- Categories B and C are NOT touched here (see FIN-15: they look truncated and need the owner to supply the PMK table).
UPDATE ter_rates
SET min_gross = 89000001
WHERE category = 'A' AND min_gross = 8900001 AND max_gross = 103000000 AND rate_percentage = 0.2400;
