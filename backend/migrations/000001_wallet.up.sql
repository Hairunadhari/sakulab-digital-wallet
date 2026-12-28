CREATE TABLE users (
 id CHAR(36) PRIMARY KEY, handle VARCHAR(24) UNIQUE NOT NULL,
 email VARCHAR(254) UNIQUE NOT NULL, role ENUM('CUSTOMER','OPERATOR') NOT NULL,
 password_hash VARCHAR(128) NOT NULL, pin_hash VARCHAR(128) NOT NULL DEFAULT '',
 failed_pin_attempts INT NOT NULL DEFAULT 0, locked_until DATETIME(6),
 created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
CREATE TABLE sessions (
 id CHAR(36) PRIMARY KEY, user_id CHAR(36) NOT NULL REFERENCES users(id),
 family_id CHAR(36) NOT NULL, refresh_hash CHAR(64) NOT NULL UNIQUE,
 expires_at DATETIME(6) NOT NULL, revoked_at DATETIME(6), INDEX(family_id),
INDEX(expires_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
CREATE TABLE accounts (
 id CHAR(36) PRIMARY KEY, user_id CHAR(36) UNIQUE REFERENCES users(id),
 kind ENUM('CUSTOMER','CLEARING') NOT NULL, currency CHAR(3) NOT NULL DEFAULT 'IDR',
 balance BIGINT NOT NULL DEFAULT 0, status ENUM('ACTIVE','FROZEN') NOT NULL DEFAULT
'ACTIVE',
 CHECK(balance BETWEEN 0 AND 9007199254740991), CHECK(currency='IDR'),
 CHECK((kind='CUSTOMER' AND user_id IS NOT NULL) OR (kind='CLEARING' AND user_id IS NULL
AND id='00000000-0000-0000-0000-000000000001'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
INSERT INTO accounts(id,kind) VALUES('00000000-0000-0000-0000-000000000001','CLEARING');
CREATE TABLE top_ups (
 id CHAR(36) PRIMARY KEY, account_id CHAR(36) NOT NULL REFERENCES accounts(id),
 provider VARCHAR(20) NOT NULL DEFAULT 'mock', payment_ref VARCHAR(100) COLLATE
utf8mb4_bin NOT NULL,
 amount BIGINT NOT NULL CHECK(amount BETWEEN 1 AND 1000000), currency CHAR(3) NOT NULL
DEFAULT 'IDR',
 status ENUM('PENDING','PAID','FAILED','EXPIRED','REVIEW') NOT NULL DEFAULT 'PENDING',
 expires_at DATETIME(6) NOT NULL, UNIQUE(provider,payment_ref),
INDEX(status,expires_at),INDEX(account_id,expires_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
CREATE TABLE payment_events (
 id CHAR(36) PRIMARY KEY, top_up_id CHAR(36) REFERENCES top_ups(id),
 provider VARCHAR(20) NOT NULL DEFAULT 'mock', event_id VARCHAR(100) COLLATE utf8mb4_bin
NOT NULL,
 payload_digest CHAR(64) NOT NULL, result VARCHAR(12) NOT NULL,
 received_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6), UNIQUE(provider,event_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
CREATE TABLE reviews (
 id CHAR(36) PRIMARY KEY, event_id CHAR(36) NOT NULL REFERENCES payment_events(id),
 reason VARCHAR(32) NOT NULL, evidence_digest CHAR(64) NOT NULL,
 recorded_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
 UNIQUE(event_id,reason,evidence_digest), INDEX(recorded_at,id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
CREATE TABLE transfer_intents (
 id CHAR(36) PRIMARY KEY, sender_id CHAR(36) NOT NULL REFERENCES accounts(id),
 recipient_id CHAR(36) NOT NULL REFERENCES accounts(id),
 amount BIGINT NOT NULL CHECK(amount BETWEEN 1 AND 1000000), currency CHAR(3) NOT NULL
DEFAULT 'IDR',
 status ENUM('OPEN','POSTED','EXPIRED') NOT NULL DEFAULT 'OPEN',
 expires_at DATETIME(6) NOT NULL, CHECK(sender_id<>recipient_id),
INDEX(sender_id,expires_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
CREATE TABLE transactions (
 id CHAR(36) PRIMARY KEY, top_up_id CHAR(36) UNIQUE REFERENCES top_ups(id),
 intent_id CHAR(36) UNIQUE REFERENCES transfer_intents(id),
 type ENUM('TOP_UP','TRANSFER') NOT NULL, amount BIGINT NOT NULL CHECK(amount BETWEEN 1
AND 1000000),
 currency CHAR(3) NOT NULL DEFAULT 'IDR', posted_at DATETIME(6) NOT NULL DEFAULT
CURRENT_TIMESTAMP(6),
 CHECK((type='TOP_UP' AND intent_id IS NULL AND top_up_id IS NOT NULL) OR
       (type='TRANSFER' AND top_up_id IS NULL AND intent_id IS NOT NULL)),
INDEX(posted_at,id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
CREATE TABLE entries (
 id CHAR(36) PRIMARY KEY, transaction_id CHAR(36) NOT NULL REFERENCES transactions(id),
 account_id CHAR(36) NOT NULL REFERENCES accounts(id), side ENUM('DEBIT','CREDIT') NOT
NULL,
 amount BIGINT NOT NULL CHECK(amount>0), UNIQUE(transaction_id,side),
UNIQUE(transaction_id,account_id), INDEX(account_id,transaction_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
CREATE TABLE request_keys (
 user_id CHAR(36) NOT NULL REFERENCES users(id), operation VARCHAR(16) NOT NULL,
request_key CHAR(36) NOT NULL,
 payload_digest CHAR(64) NOT NULL, resource_id CHAR(36) NOT NULL, response_status
SMALLINT NOT NULL,
 PRIMARY KEY(user_id,operation,request_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
CREATE TABLE outbox (
 id CHAR(36) PRIMARY KEY, transaction_id CHAR(36) NOT NULL UNIQUE REFERENCES
transactions(id),
 topic VARCHAR(64) NOT NULL DEFAULT 'wallet.posted', published_at DATETIME(6),
 attempts INT NOT NULL DEFAULT 0, next_attempt_at DATETIME(6) NOT NULL DEFAULT
CURRENT_TIMESTAMP(6),
 INDEX(published_at,next_attempt_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
CREATE TABLE notifications (
 id CHAR(36) PRIMARY KEY, event_id CHAR(36) NOT NULL REFERENCES outbox(id),
 user_id CHAR(36) NOT NULL REFERENCES users(id), created_at DATETIME(6) NOT NULL DEFAULT
CURRENT_TIMESTAMP(6),
 UNIQUE(event_id,user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
CREATE TABLE audit_log (
 id CHAR(36) PRIMARY KEY, actor_id CHAR(36) REFERENCES users(id), action VARCHAR(64) NOT
NULL,
 request_id CHAR(36) NOT NULL, outcome VARCHAR(32) NOT NULL, created_at DATETIME(6) NOT
NULL DEFAULT CURRENT_TIMESTAMP(6),
 INDEX(actor_id,created_at), INDEX(request_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
