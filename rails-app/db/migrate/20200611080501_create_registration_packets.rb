class CreateRegistrationPackets < ActiveRecord::Migration[6.0]
  def change
    create_table :registration_packets do |t|
      t.references :deal, null: false, foreign_key: true, index: { unique: true }
      t.string :jurisdiction, null: false
      t.string :currency, null: false, default: "USD"
      t.jsonb :fee_lines, null: false, default: []
      t.bigint :total_cents, null: false, default: 0
      t.jsonb :documents, null: false, default: []
      t.jsonb :temp_tag, null: false, default: {}
      t.jsonb :title, null: false, default: {}
      t.jsonb :lien_filing, null: false, default: {}
      t.date :submission_due_on
      t.jsonb :warnings, null: false, default: []
      t.jsonb :rejections, null: false, default: []
      t.datetime :prepared_at
      t.timestamps
    end
  end
end
