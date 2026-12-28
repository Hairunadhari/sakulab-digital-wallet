# SakuLab — Digital Wallet

SakuLab is a full-stack digital wallet application built with Golang and Next.js. The project simulates digital financial services, including wallet management, balance top-ups, peer-to-peer transfers, and transaction history.

The backend follows Clean Architecture principles and a modular monolith approach to maintain separation of concerns, scalability, and maintainability.

## Features

- User registration and authentication
- JWT-based authentication
- Wallet and balance management
- Simulated balance top-up
- Peer-to-peer money transfer
- Transaction history
- Double-entry ledger
- Database transaction management
- RESTful API
- Responsive web interface
- Automated build pipeline using GitHub Actions

## Tech Stack

### Backend

| Technology | Purpose |
|---|---|
| Golang | Backend programming language |
| Echo | HTTP web framework |
| MariaDB | Relational database |
| SQLx | Database access |
| Golang Migrate | Database migration |
| JWT | Authentication |
| Clean Architecture | Application architecture |

### Frontend

| Technology | Purpose |
|---|---|
| Next.js | Frontend framework |
| React | UI library |
| TypeScript | Type-safe programming |
| Tailwind CSS | UI styling |

### Development Tools

- Git & GitHub
- GitHub Actions
- Visual Studio Code
- DBeaver
- Laragon

## System Architecture

```text
+------------------------+
|    Next.js Frontend    |
+-----------+------------+
            |
         REST API
            |
+-----------v------------+
|    Go / Echo Backend   |
+-----------+------------+
            |
+-----------v------------+
|    Application Layer   |
|     Business Logic     |
+-----------+------------+
            |
+-----------v------------+
|    Repository Layer    |
+-----------+------------+
            |
+-----------v------------+
|        MariaDB         |
+------------------------+
```

The application separates HTTP transport, business logic, database access, and infrastructure responsibilities.

## Project Structure

```text
sakulab/
├── .github/
│   └── workflows/
│       └── ci.yml
├── backend/
│   ├── cmd/
│   │   └── api/
│   ├── internal/
│   │   ├── config/
│   │   ├── ports/
│   │   ├── store/
│   │   └── transport/
│   ├── migrations/
│   ├── go.mod
│   └── go.sum
├── frontend/
│   ├── src/
│   │   └── app/
│   ├── package.json
│   ├── package-lock.json
│   └── tsconfig.json
├── .gitignore
└── README.md
```

## Getting Started

### Prerequisites

Make sure the following tools are installed:

- Go (version specified in `backend/go.mod`)
- Node.js and npm
- MariaDB
- Git

### 1. Clone the Repository

```bash
git clone https://github.com/YOUR_USERNAME/sakulab-digital-wallet.git

cd sakulab-digital-wallet
```

### 2. Create the Database

Start the MariaDB service and execute the following SQL commands:

```sql
CREATE DATABASE IF NOT EXISTS sakulab;

CREATE DATABASE IF NOT EXISTS sakulab_test;
```

### 3. Install Backend Dependencies

```bash
go -C backend mod download
```

### 4. Initialize Environment Configuration

```bash
go -C backend run ./cmd/api init
```

Update the database configuration in `backend/.env` according to your local environment.

```env
DB_ADDR=127.0.0.1:3306
DB_NAME=sakulab
DB_USER=root
DB_PASSWORD=
```

Keep all other generated configuration values and secrets.

### 5. Run Database Migrations

```bash
go -C backend run ./cmd/api migrate
```

### 6. Start the Backend

```bash
go -C backend run ./cmd/api serve
```

### 7. Install Frontend Dependencies

Open a new terminal:

```bash
npm --prefix frontend install
```

### 8. Start the Frontend

```bash
npm --prefix frontend run dev
```

### Application URLs

| Service | URL |
|---|---|
| Frontend | http://localhost:3000 |
| Backend | http://localhost:8080 |

Register a new account through the application before accessing the wallet dashboard.

## Transaction Flow

### Balance Top-Up

```text
User submits a top-up request
              |
              v
Backend validates the request
              |
              v
Process simulated top-up
              |
              v
Record transaction and ledger entries
              |
              v
Update wallet balance
```

### Money Transfer

```text
User submits a transfer request
              |
              v
Validate sender and recipient
              |
              v
Validate available balance
              |
              v
Execute database transaction
              |
              v
Record debit and credit entries
              |
              v
Return transaction result
```

Database transactions help maintain data consistency during financial operations.

## Security

The application implements several fundamental security practices:

- JWT-based authentication
- Password hashing
- Request validation
- Environment-based configuration
- Database transaction management
- Separation of application responsibilities

Sensitive configuration files are excluded from version control.

## Continuous Integration

This project uses GitHub Actions to automate the build process.

The workflow configuration is located at:

```text
.github/workflows/ci.yml
```

The pipeline runs on configured push and pull request events.

### Backend Pipeline

```text
Checkout Repository
        |
        v
Setup Go Environment
        |
        v
Install Dependencies
        |
        v
Build Backend
```

### Frontend Pipeline

```text
Checkout Repository
        |
        v
Setup Node.js Environment
        |
        v
Install Dependencies
        |
        v
Build Frontend
```

The backend and frontend build jobs run independently.

Continuous deployment is planned for a future release.

## Git Branching Strategy

| Branch | Purpose |
|---|---|
| `main` | Stable application version |
| `develop` | Development branch |
| `feature/*` | New feature development |
| `fix/*` | Bug fixes |

### Development Workflow

```text
feature/* → develop → main
```

### Commit Convention

This project follows Conventional Commits.

```text
feat: implement wallet transfer
fix: resolve balance validation
refactor: improve repository layer
docs: update project documentation
ci: configure GitHub Actions
chore: update dependencies
```

## Future Improvements

- [ ] Redis caching and rate limiting
- [ ] RabbitMQ message broker
- [ ] Transactional outbox and background workers
- [ ] Real-time notifications using WebSocket
- [ ] Unit and integration testing
- [ ] Application monitoring and observability
- [ ] Docker containerization
- [ ] Continuous deployment
- [ ] Payment gateway integration

## Disclaimer

SakuLab is an educational and portfolio project designed to demonstrate backend engineering concepts and digital wallet workflows.

It uses simulated financial transactions and is not intended for production financial services or real-money transactions.

## Author

**Hairun Adhari**

Backend Developer

Interested in Golang, backend architecture, distributed systems, and financial technology.

---

Built with Golang and Next.js.