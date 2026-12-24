-- Q01
SELECT l_returnflag, l_linestatus, SUM(l_quantity) AS units, SUM(l_extendedprice) AS gross,
       SUM(l_extendedprice*(1-l_discount)) AS net, SUM(l_extendedprice*(1-l_discount)*(1+l_tax)) AS charged,
       AVG(l_quantity) AS mean_units, AVG(l_extendedprice) AS mean_price, AVG(l_discount) AS mean_discount, COUNT(*) AS line_count
FROM dbench_h_lineitem
WHERE l_shipdate <= CAST('1998-09-02' AS DATE)
GROUP BY l_returnflag, l_linestatus
ORDER BY l_returnflag, l_linestatus

-- Q02
SELECT s.s_acctbal, s.s_name, n.n_name, p.p_partkey, p.p_mfgr, s.s_address, s.s_phone, s.s_comment
FROM dbench_h_part p
JOIN dbench_h_partsupp ps ON ps.ps_partkey=p.p_partkey
JOIN dbench_h_supplier s ON s.s_suppkey=ps.ps_suppkey
JOIN dbench_h_nation n ON n.n_nationkey=s.s_nationkey
JOIN dbench_h_region r ON r.r_regionkey=n.n_regionkey
WHERE p.p_type LIKE '%BRASS' AND p.p_size=15 AND r.r_name='EUROPE'
  AND ps.ps_supplycost=(
    SELECT MIN(x.ps_supplycost) FROM dbench_h_partsupp x
    JOIN dbench_h_supplier a ON a.s_suppkey=x.ps_suppkey
    JOIN dbench_h_nation b ON b.n_nationkey=a.s_nationkey
    WHERE b.n_regionkey=r.r_regionkey AND x.ps_partkey=p.p_partkey)
ORDER BY s.s_acctbal DESC, n.n_name, s.s_name, p.p_partkey

-- Q03
SELECT o.o_orderkey, SUM(l.l_extendedprice*(1-l.l_discount)) AS net_sales, o.o_orderdate, o.o_shippriority
FROM dbench_h_customer c
JOIN dbench_h_orders o ON o.o_custkey=c.c_custkey
JOIN dbench_h_lineitem l ON l.l_orderkey=o.o_orderkey
WHERE c.c_mktsegment='BUILDING' AND o.o_orderdate < CAST('1995-03-15' AS DATE)
  AND l.l_shipdate > CAST('1995-03-15' AS DATE)
GROUP BY o.o_orderkey, o.o_orderdate, o.o_shippriority
ORDER BY net_sales DESC, o.o_orderdate

-- Q04
SELECT o.o_orderpriority, COUNT(*) AS order_count
FROM dbench_h_orders o
WHERE o.o_orderdate >= CAST('1993-07-01' AS DATE) AND o.o_orderdate < CAST('1993-10-01' AS DATE)
  AND EXISTS (SELECT 1 FROM dbench_h_lineitem l WHERE l.l_orderkey=o.o_orderkey AND l.l_receiptdate>l.l_commitdate)
GROUP BY o.o_orderpriority
ORDER BY o.o_orderpriority

-- Q05
SELECT n.n_name, SUM(l.l_extendedprice*(1-l.l_discount)) AS local_sales
FROM dbench_h_region r
JOIN dbench_h_nation n ON n.n_regionkey=r.r_regionkey
JOIN dbench_h_customer c ON c.c_nationkey=n.n_nationkey
JOIN dbench_h_orders o ON o.o_custkey=c.c_custkey
JOIN dbench_h_lineitem l ON l.l_orderkey=o.o_orderkey
JOIN dbench_h_supplier s ON s.s_suppkey=l.l_suppkey AND s.s_nationkey=n.n_nationkey
WHERE r.r_name='ASIA' AND o.o_orderdate >= CAST('1994-01-01' AS DATE) AND o.o_orderdate < CAST('1995-01-01' AS DATE)
GROUP BY n.n_name
ORDER BY local_sales DESC

-- Q06
SELECT SUM(l_discount*l_extendedprice) AS lost_sales
FROM dbench_h_lineitem
WHERE l_shipdate >= CAST('1994-01-01' AS DATE) AND l_shipdate < CAST('1995-01-01' AS DATE)
  AND l_quantity<24 AND l_discount BETWEEN 0.05 AND 0.07

-- Q07
SELECT sn.n_name AS origin, cn.n_name AS destination, YEAR(l.l_shipdate) AS ship_year,
       SUM(l.l_extendedprice*(1-l.l_discount)) AS net_sales
FROM dbench_h_lineitem l
JOIN dbench_h_supplier s ON s.s_suppkey=l.l_suppkey
JOIN dbench_h_nation sn ON sn.n_nationkey=s.s_nationkey
JOIN dbench_h_orders o ON o.o_orderkey=l.l_orderkey
JOIN dbench_h_customer c ON c.c_custkey=o.o_custkey
JOIN dbench_h_nation cn ON cn.n_nationkey=c.c_nationkey
WHERE sn.n_name IN ('FRANCE','GERMANY') AND cn.n_name IN ('FRANCE','GERMANY')
  AND sn.n_nationkey<>cn.n_nationkey AND l.l_shipdate >= CAST('1995-01-01' AS DATE)
  AND l.l_shipdate < CAST('1997-01-01' AS DATE)
GROUP BY sn.n_name, cn.n_name, YEAR(l.l_shipdate)
ORDER BY origin, destination, ship_year

-- Q08
SELECT YEAR(o.o_orderdate) AS order_year,
       SUM(CASE WHEN sn.n_name='BRAZIL' THEN l.l_extendedprice*(1-l.l_discount) ELSE 0 END) /
       NULLIF(SUM(l.l_extendedprice*(1-l.l_discount)),0) AS market_share
FROM dbench_h_orders o
JOIN dbench_h_customer c ON c.c_custkey=o.o_custkey
JOIN dbench_h_nation cn ON cn.n_nationkey=c.c_nationkey
JOIN dbench_h_region r ON r.r_regionkey=cn.n_regionkey
JOIN dbench_h_lineitem l ON l.l_orderkey=o.o_orderkey
JOIN dbench_h_supplier s ON s.s_suppkey=l.l_suppkey
JOIN dbench_h_nation sn ON sn.n_nationkey=s.s_nationkey
JOIN dbench_h_part p ON p.p_partkey=l.l_partkey
WHERE r.r_name='AMERICA' AND p.p_type='ECONOMY ANODIZED STEEL'
  AND o.o_orderdate >= CAST('1995-01-01' AS DATE) AND o.o_orderdate < CAST('1997-01-01' AS DATE)
GROUP BY YEAR(o.o_orderdate)
ORDER BY order_year

-- Q09
SELECT n.n_name, YEAR(o.o_orderdate) AS order_year,
       SUM(l.l_extendedprice*(1-l.l_discount)-ps.ps_supplycost*l.l_quantity) AS profit
FROM dbench_h_part p
JOIN dbench_h_lineitem l ON l.l_partkey=p.p_partkey
JOIN dbench_h_orders o ON o.o_orderkey=l.l_orderkey
JOIN dbench_h_partsupp ps ON ps.ps_partkey=l.l_partkey AND ps.ps_suppkey=l.l_suppkey
JOIN dbench_h_supplier s ON s.s_suppkey=l.l_suppkey
JOIN dbench_h_nation n ON n.n_nationkey=s.s_nationkey
WHERE p.p_name LIKE '%green%'
GROUP BY n.n_name, YEAR(o.o_orderdate)
ORDER BY n.n_name, order_year DESC

-- Q10
SELECT c.c_custkey, c.c_name, SUM(l.l_extendedprice*(1-l.l_discount)) AS returns_net,
       c.c_acctbal, n.n_name, c.c_address, c.c_phone, c.c_comment
FROM dbench_h_orders o
JOIN dbench_h_customer c ON c.c_custkey=o.o_custkey
JOIN dbench_h_nation n ON n.n_nationkey=c.c_nationkey
JOIN dbench_h_lineitem l ON l.l_orderkey=o.o_orderkey
WHERE l.l_returnflag='R' AND o.o_orderdate >= CAST('1993-10-01' AS DATE) AND o.o_orderdate < CAST('1994-01-01' AS DATE)
GROUP BY c.c_custkey, c.c_name, c.c_acctbal, n.n_name, c.c_address, c.c_phone, c.c_comment
ORDER BY returns_net DESC

-- Q11
WITH inventory AS (
  SELECT ps.ps_partkey, SUM(ps.ps_availqty*ps.ps_supplycost) AS stock_value
  FROM dbench_h_partsupp ps
  JOIN dbench_h_supplier s ON s.s_suppkey=ps.ps_suppkey
  JOIN dbench_h_nation n ON n.n_nationkey=s.s_nationkey
  WHERE n.n_name='GERMANY' GROUP BY ps.ps_partkey
)
SELECT ps_partkey, stock_value FROM inventory
WHERE stock_value > (SELECT SUM(stock_value)*0.0001 FROM inventory)
ORDER BY stock_value DESC

-- Q12
SELECT l.l_shipmode,
       SUM(CASE WHEN o.o_orderpriority IN ('1-URGENT','2-HIGH') THEN 1 ELSE 0 END) AS high_count,
       SUM(CASE WHEN o.o_orderpriority IN ('1-URGENT','2-HIGH') THEN 0 ELSE 1 END) AS low_count
FROM dbench_h_lineitem l
JOIN dbench_h_orders o ON o.o_orderkey=l.l_orderkey
WHERE l.l_shipmode IN ('SHIP','MAIL') AND l.l_shipdate<l.l_commitdate AND l.l_commitdate<l.l_receiptdate
  AND l.l_receiptdate >= CAST('1994-01-01' AS DATE) AND l.l_receiptdate < CAST('1995-01-01' AS DATE)
GROUP BY l.l_shipmode
ORDER BY l.l_shipmode

-- Q13
SELECT x.order_count, COUNT(*) AS customers
FROM (SELECT c.c_custkey, COUNT(o.o_orderkey) AS order_count
      FROM dbench_h_customer c LEFT JOIN dbench_h_orders o
      ON o.o_custkey=c.c_custkey AND o.o_comment NOT LIKE '%special%requests%'
      GROUP BY c.c_custkey) x
GROUP BY x.order_count
ORDER BY customers DESC, x.order_count DESC

-- Q14
SELECT 100.0*SUM(CASE WHEN p.p_type LIKE 'PROMO%' THEN l.l_extendedprice*(1-l.l_discount) ELSE 0 END)
       / NULLIF(SUM(l.l_extendedprice*(1-l.l_discount)),0) AS promo_pct
FROM dbench_h_lineitem l
JOIN dbench_h_part p ON p.p_partkey=l.l_partkey
WHERE l.l_shipdate >= CAST('1995-09-01' AS DATE) AND l.l_shipdate < CAST('1995-10-01' AS DATE)

-- Q15
WITH sales AS (
  SELECT l_suppkey, SUM(l_extendedprice*(1-l_discount)) AS net_sales
  FROM dbench_h_lineitem
  WHERE l_shipdate >= CAST('1996-01-01' AS DATE) AND l_shipdate < CAST('1996-04-01' AS DATE)
  GROUP BY l_suppkey
)
SELECT s.s_suppkey, s.s_name, s.s_address, s.s_phone, x.net_sales
FROM sales x JOIN dbench_h_supplier s ON s.s_suppkey=x.l_suppkey
WHERE x.net_sales=(SELECT MAX(net_sales) FROM sales)
ORDER BY s.s_suppkey

-- Q16
SELECT p.p_brand, p.p_type, p.p_size, COUNT(DISTINCT ps.ps_suppkey) AS suppliers
FROM dbench_h_partsupp ps JOIN dbench_h_part p ON p.p_partkey=ps.ps_partkey
WHERE p.p_size IN (49,14,23,45,19,3,36,9) AND p.p_brand<>'Brand#45' AND p.p_type NOT LIKE 'MEDIUM POLISHED%'
  AND NOT EXISTS (SELECT 1 FROM dbench_h_supplier s WHERE s.s_suppkey=ps.ps_suppkey AND s.s_comment LIKE '%Customer%Complaints%')
GROUP BY p.p_brand, p.p_type, p.p_size
ORDER BY suppliers DESC, p.p_brand, p.p_type, p.p_size

-- Q17
SELECT SUM(l.l_extendedprice)/7.0 AS yearly
FROM dbench_h_lineitem l JOIN dbench_h_part p ON p.p_partkey=l.l_partkey
WHERE p.p_brand='Brand#23' AND p.p_container='MED BOX'
  AND l.l_quantity < (SELECT AVG(x.l_quantity)*0.2 FROM dbench_h_lineitem x WHERE x.l_partkey=p.p_partkey)

-- Q18
SELECT c.c_name, c.c_custkey, o.o_orderkey, o.o_orderdate, o.o_totalprice, big.units
FROM (SELECT l_orderkey, SUM(l_quantity) AS units FROM dbench_h_lineitem
      GROUP BY l_orderkey HAVING SUM(l_quantity)>300) big
JOIN dbench_h_orders o ON o.o_orderkey=big.l_orderkey
JOIN dbench_h_customer c ON c.c_custkey=o.o_custkey
ORDER BY o.o_totalprice DESC, o.o_orderdate

-- Q19
SELECT SUM(l.l_extendedprice*(1-l.l_discount)) AS net_sales
FROM dbench_h_lineitem l JOIN dbench_h_part p ON p.p_partkey=l.l_partkey
WHERE l.l_shipmode IN ('AIR','AIR REG') AND l.l_shipinstruct='DELIVER IN PERSON' AND (
  (p.p_brand='Brand#12' AND p.p_container IN ('SM BOX','SM CASE','SM PKG','SM PACK')
    AND p.p_size BETWEEN 1 AND 5 AND l.l_quantity BETWEEN 1 AND 11)
  OR (p.p_brand='Brand#23' AND p.p_container IN ('MED BOX','MED BAG','MED PKG','MED PACK')
    AND p.p_size BETWEEN 1 AND 10 AND l.l_quantity BETWEEN 10 AND 20)
  OR (p.p_brand='Brand#34' AND p.p_container IN ('LG BOX','LG CASE','LG PKG','LG PACK')
    AND p.p_size BETWEEN 1 AND 15 AND l.l_quantity BETWEEN 20 AND 30))

-- Q20
SELECT s.s_name, s.s_address
FROM dbench_h_supplier s JOIN dbench_h_nation n ON n.n_nationkey=s.s_nationkey
WHERE n.n_name='CANADA' AND EXISTS (
  SELECT 1 FROM dbench_h_partsupp ps
  JOIN dbench_h_part p ON p.p_partkey=ps.ps_partkey
  JOIN (SELECT l_partkey, l_suppkey, SUM(l_quantity) AS units FROM dbench_h_lineitem
        WHERE l_shipdate >= CAST('1994-01-01' AS DATE) AND l_shipdate < CAST('1995-01-01' AS DATE)
        GROUP BY l_partkey,l_suppkey) x ON x.l_partkey=ps.ps_partkey AND x.l_suppkey=ps.ps_suppkey
  WHERE ps.ps_suppkey=s.s_suppkey AND p.p_name LIKE 'forest%' AND ps.ps_availqty>x.units*0.5)
ORDER BY s.s_name

-- Q21
SELECT s.s_name, COUNT(*) AS late_count
FROM dbench_h_supplier s
JOIN dbench_h_nation n ON n.n_nationkey=s.s_nationkey
JOIN dbench_h_lineitem l ON l.l_suppkey=s.s_suppkey
JOIN dbench_h_orders o ON o.o_orderkey=l.l_orderkey
WHERE n.n_name='SAUDI ARABIA' AND o.o_orderstatus='F' AND l.l_receiptdate>l.l_commitdate
  AND EXISTS (SELECT 1 FROM dbench_h_lineitem x WHERE x.l_orderkey=l.l_orderkey AND x.l_suppkey<>l.l_suppkey)
  AND NOT EXISTS (SELECT 1 FROM dbench_h_lineitem y WHERE y.l_orderkey=l.l_orderkey
                  AND y.l_suppkey<>l.l_suppkey AND y.l_receiptdate>y.l_commitdate)
GROUP BY s.s_name
ORDER BY late_count DESC,s.s_name

-- Q22
WITH prospects AS (
  SELECT c_custkey, SUBSTRING(c_phone,1,2) AS country_code, c_acctbal
  FROM dbench_h_customer WHERE SUBSTRING(c_phone,1,2) IN ('13','31','23','29','30','18','17')
)
SELECT p.country_code, COUNT(*) AS customers, SUM(p.c_acctbal) AS total_balance
FROM prospects p
WHERE p.c_acctbal > (SELECT AVG(c_acctbal) FROM prospects WHERE c_acctbal>0)
  AND NOT EXISTS (SELECT 1 FROM dbench_h_orders o WHERE o.o_custkey=p.c_custkey)
GROUP BY p.country_code
ORDER BY p.country_code
