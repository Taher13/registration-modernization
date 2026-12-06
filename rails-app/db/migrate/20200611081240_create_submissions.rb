class CreateSubmissions < ActiveRecord::Migration[6.0]
  def change
    create_table :submissions do |t|
      t.references :deal, null: false, foreign_key: true
      t.string :kind, null: false
      t.string :service, null: false
      t.string :path, null: false
      t.string :idempotency_key, null: false
      t.jsonb :payload, null: false, default: {}
      t.string :status, null: false, default: "pending"
      t.jsonb :response_body
      t.integer :response_status
      t.datetime :sent_at
      t.timestamps
    end
    add_index :submissions, :idempotency_key
    add_index :submissions, [:deal_id, :kind]
  end
end
