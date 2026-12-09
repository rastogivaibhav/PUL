"""PUL core schema

Revision ID: 0001_core
Revises:
Create Date: 2026-07-03
"""
from alembic import op
import sqlalchemy as sa

revision = "0001_core"
down_revision = None
branch_labels = None
depends_on = None

def upgrade():
    op.create_table("apps", sa.Column("id", sa.Text(), primary_key=True), sa.Column("json", sa.Text(), nullable=False), sa.Column("created_at", sa.Text(), nullable=False))
    op.create_table("receipts", sa.Column("id", sa.Text(), primary_key=True), sa.Column("json", sa.Text(), nullable=False), sa.Column("ts", sa.Text(), nullable=False), sa.Column("idempotency_key", sa.Text()))
    op.create_table("approvals", sa.Column("id", sa.Text(), primary_key=True), sa.Column("json", sa.Text(), nullable=False), sa.Column("created_at", sa.Text(), nullable=False), sa.Column("status", sa.Text(), nullable=False))
    op.create_table("idempotency", sa.Column("key", sa.Text(), primary_key=True), sa.Column("receipt_id", sa.Text(), nullable=False))
    op.create_index("idx_receipts_ts", "receipts", ["ts"])
    op.create_index("idx_approvals_status", "approvals", ["status"])

def downgrade():
    op.drop_index("idx_approvals_status", table_name="approvals")
    op.drop_index("idx_receipts_ts", table_name="receipts")
    op.drop_table("idempotency")
    op.drop_table("approvals")
    op.drop_table("receipts")
    op.drop_table("apps")
