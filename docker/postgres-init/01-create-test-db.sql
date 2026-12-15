SELECT 'CREATE DATABASE flow_payment_test'
WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = 'flow_payment_test')\gexec
