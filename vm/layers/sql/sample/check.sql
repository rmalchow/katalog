-- vm/test.sh: a window-function query on PostgreSQL started by katalog-pg.
CREATE TEMP TABLE sales (warehouse text, sku text, units int);
INSERT INTO sales VALUES ('A', 'x', 5), ('A', 'y', 9), ('A', 'z', 1), ('A', 'w', 7), ('B', 'x', 3);
SELECT warehouse, sku, units FROM (
  SELECT *, rank() OVER (PARTITION BY warehouse ORDER BY units DESC) AS r FROM sales
) t WHERE r <= 3 ORDER BY warehouse, units DESC;
